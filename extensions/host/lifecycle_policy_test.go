package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func TestHostCompletedObservationDailyCatchupAndRealPolicy(t *testing.T) {
	t.Run("separate", func(t *testing.T) { testHostCompletedObservation(t, false) })
	t.Run("shared", func(t *testing.T) { testHostCompletedObservation(t, true) })
}

func testHostCompletedObservation(t *testing.T, shared bool) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ext.db")
	openStore := store.OpenDurable
	if shared {
		path = filepath.Join(filepath.Dir(path), "weknora.db")
		core, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = core.Exec(`
			PRAGMA journal_mode=WAL;
			CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, dirty INTEGER NOT NULL);
			INSERT INTO schema_migrations VALUES (51, 0);
			CREATE TABLE knowledge_bases (id TEXT PRIMARY KEY);
			CREATE TABLE chunks (id TEXT PRIMARY KEY);
			CREATE TABLE knowledges (id TEXT PRIMARY KEY, tenant_id INTEGER, knowledge_base_id TEXT, title TEXT, deleted_at TEXT);
			INSERT INTO knowledges VALUES
				('doc-active', 7, 'kb-a', 'Native active', NULL),
				('doc-stale', 7, 'kb-a', 'Native stale', NULL),
				('doc-pending', 7, 'kb-a', 'Native pending', NULL),
				('doc-hidden', 9, 'kb-a', 'Other tenant', NULL);
		`)
		closeErr := core.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("prepare Core fixture: %v / %v", err, closeErr)
		}
		openStore = store.OpenSharedDurable
	}
	db, err := openStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "stale-seed", TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "doc-stale", ToState: lifecycle.Active, Reason: "seed", OccurredAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err = lifecycle.NewConfiguration(db).PutAnnotations(ctx, lifecycle.Scope{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "doc-stale"}, lifecycle.Annotations{EffectiveUntil: &past}, 0); err != nil {
		t.Fatal(err)
	}
	db.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
			return
		}
		if r.URL.Path == "/api/v1/knowledge/batch" {
			docs := []any{}
			for _, id := range r.URL.Query()["ids"] {
				if id == "doc-active" || id == "doc-stale" {
					docs = append(docs, map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": "kb-a", "metadata": map[string]string{}})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": docs})
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/knowledge") {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "total": 2, "page": 1, "page_size": 50, "data": []any{map[string]any{"id": "doc-active", "tenant_id": 7, "knowledge_base_id": "kb-a", "parse_status": "completed", "updated_at": "2026-10-31T00:00:00Z"}, map[string]any{"id": "doc-stale", "tenant_id": 7, "knowledge_base_id": "kb-a", "parse_status": "completed", "updated_at": "2026-10-31T00:00:00Z"}}})
	}))
	defer api.Close()
	env := workerEnv()
	env["AGENTRAG_EXT_DB"] = path
	env["AGENTRAG_WEKNORA_URL"] = api.URL
	env["AGENTRAG_KB_IDS"] = "kb-a"
	const key = "shared-management-test-credential"
	if shared {
		delete(env, "AGENTRAG_EXT_DB")
		env["AGENTRAG_DB_MODE"], env["DB_DRIVER"], env["DB_PATH"] = "shared", "sqlite", path
		env["AGENTRAG_MANAGEMENT_KEY"] = key
	}
	cfg, err := LoadConfig(envReader(env))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ReconcileInterval = 10 * time.Millisecond
	l := listener(t)
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(run, cfg, l, func(string) {}) }()
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		body := `{"request_id":"real-policy","session_id":"s","mode":"rag","tenant_id":7,"knowledge_base_ids":["kb-a"],"knowledge_ids":["doc-active","doc-stale","unknown"]}`
		req, _ := http.NewRequest(http.MethodPost, "http://"+l.Addr().String()+"/bridge/before-retrieve", strings.NewReader(body))
		req.Header.Set(bridge.VersionHeader, bridge.Version)
		resp, err := client.Do(req)
		if err == nil {
			var decision contract.BeforeRetrieveResponse
			decodeErr := json.NewDecoder(resp.Body).Decode(&decision)
			resp.Body.Close()
			if resp.StatusCode == 200 && decodeErr == nil && reflect.DeepEqual(decision.KnowledgeIDs, []string{"doc-active"}) && reflect.DeepEqual(decision.ExcludedDocumentIDs, []string{"doc-stale", "unknown"}) && !decision.DenyAll {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("real Host policy/Observer/daily catch-up did not converge")
		}
		select {
		case err := <-done:
			t.Fatalf("Host stopped before policy converged: %v", err)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if shared {
		req, err := http.NewRequest(http.MethodPost, "http://"+l.Addr().String()+"/management/lifecycle",
			strings.NewReader(`{"action":"overview","tenant_id":7,"knowledge_base_id":"kb-a"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set(bridge.VersionHeader, bridge.Version)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var overview struct {
			Data struct {
				Total    int            `json:"total"`
				Counts   map[string]int `json:"counts"`
				Degraded bool           `json:"degraded"`
				Docs     []struct {
					ID    string `json:"document_id"`
					Title string `json:"title"`
				} `json:"documents"`
			} `json:"data"`
		}
		err = json.NewDecoder(resp.Body).Decode(&overview)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || overview.Data.Degraded || overview.Data.Total != 3 ||
			len(overview.Data.Docs) != 3 || overview.Data.Counts["pending"] != 1 ||
			overview.Data.Counts["active"] != 1 || overview.Data.Counts["stale"] != 1 {
			t.Fatalf("shared workbench overview: HTTP %d, %+v, %v", resp.StatusCode, overview.Data, err)
		}
		if overview.Data.Docs[1].ID != "doc-pending" || overview.Data.Docs[1].Title != "Native pending" {
			t.Fatalf("native pending document omitted or renamed: %+v", overview.Data.Docs[1])
		}
	}
	cancel()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	db, err = openStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, want := range map[string]lifecycle.State{"doc-active": lifecycle.Active, "doc-stale": lifecycle.Stale} {
		got, err := lifecycle.NewStore(db).Current(ctx, lifecycle.Scope{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: id})
		if err != nil || got.State != want {
			t.Fatalf("%s=%+v %v", id, got, err)
		}
	}
}
