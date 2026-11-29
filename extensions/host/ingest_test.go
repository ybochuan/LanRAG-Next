package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
)

func TestWorkerIngestEventWakesVerifiedReconciliation(t *testing.T) {
	var completed atomic.Bool
	var scans atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, `{"status":"ok"}`)
		case "/api/v1/knowledge-bases/kb/knowledge":
			status, updated := "processing", "2026-11-29T00:00:00Z"
			if completed.Load() {
				status, updated = "completed", "2026-11-29T00:00:02Z"
			}
			scans.Add(1)
			fmt.Fprintf(w, `{"success":true,"page":1,"page_size":50,"total":1,"data":[{"id":"doc","tenant_id":7,"knowledge_base_id":"kb","parse_status":%q,"updated_at":%q}]}`, status, updated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	env := workerEnv()
	key := strings.Repeat("i", 32)
	env["AGENTRAG_INGEST_EVENT_KEY"] = key
	env["AGENTRAG_EXT_DB"] = filepath.Join(t.TempDir(), "ext.db")
	env["AGENTRAG_WEKNORA_URL"], env["AGENTRAG_KB_IDS"] = upstream.URL, "kb"
	cfg, err := LoadConfig(envReader(env))
	if err != nil {
		t.Fatal(err)
	}
	l := listener(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, cfg, l, func(string) {}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	monitor, err := sql.Open("sqlite", cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer monitor.Close()
	counts := func(query string) int {
		var n int
		if err := monitor.QueryRow(query).Scan(&n); err != nil {
			return -1
		}
		return n
	}
	wait := func(verified func() bool) {
		t.Helper()
		deadline := time.Now().Add(9 * time.Second)
		for !verified() {
			if time.Now().After(deadline) {
				t.Fatalf("verification timed out after %d Core scans", scans.Load())
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	wait(func() bool {
		return counts("SELECT COUNT(*) FROM ext_ingest_observations WHERE parse_status='processing'") == 1
	})
	post := func(id, at string) {
		t.Helper()
		body := fmt.Sprintf(`{"tenant_id":7,"knowledge_base_id":"kb","document_id":"doc","source_event_id":%q,"stage":"terminal","attempt":1,"parse_status":"completed","source_updated_at":%q}`, id, at)
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+l.Addr().String()+"/bridge/ingest-event", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set(bridge.VersionHeader, bridge.Version)
		r.Header.Set("Authorization", "Bearer "+key)
		client := &http.Client{Timeout: time.Second}
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var ack struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&ack); err != nil || resp.StatusCode != 200 || ack.Status != "accepted" {
			t.Fatalf("ingress HTTP %d, ack=%q, error=%v", resp.StatusCode, ack.Status, err)
		}
	}
	post("first", "2026-11-29T00:00:01Z")
	wait(func() bool { return scans.Load() >= 2 })
	if counts("SELECT COUNT(*) FROM ext_lifecycle_events") != 0 {
		t.Fatal("Host advanced governance without native completion")
	}
	completed.Store(true)
	post("second", "2026-11-29T00:00:02Z")
	wait(func() bool {
		return counts("SELECT COUNT(*) FROM ext_ingest_observations WHERE parse_status='completed'") == 1 &&
			counts("SELECT COUNT(*) FROM ext_lifecycle_current WHERE state='active'") == 1 &&
			counts("SELECT COUNT(*) FROM ext_projection_outbox") > 0
	})
}

func TestIngestCredentialRequiresDedicatedWorkerKey(t *testing.T) {
	setting := "AGENTRAG_INGEST_EVENT_KEY"
	key := strings.Repeat("i", 32)
	if _, err := LoadConfig(envReader(map[string]string{setting: key})); err == nil {
		t.Fatal("probe mode accepted ingest credential")
	}
	for _, secret := range []string{"short", key} {
		env := workerEnv()
		env[setting], env["AGENTRAG_MANAGEMENT_KEY"] = secret, key
		if _, err := LoadConfig(envReader(env)); err == nil {
			t.Fatal("worker accepted short or reused ingest credential")
		}
	}
}
