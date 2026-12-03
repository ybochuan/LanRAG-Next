package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

func TestManagedAssociationRejectsRenamedLegacyMapping(t *testing.T) {
	ctx := t.Context()
	db := tagDatabase(t)
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a','gov:family:legacy','renamed',1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// This would be a no-op based on the native names alone. The mapped legacy
	// tag has lost its reserved name and therefore requires review.
	client, err := weknora.NewClient("http://127.0.0.1:1", "fixture-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	managed := NewManagedStore(NewHTTPStore(client), db, strings.Repeat("k", 32))
	err = managed.applyManaged(ctx, Scope{7, "kb-a", "doc-a"}, familyNamespace, "op", "removed", []Tag{{ID: "renamed", Name: "ordinary"}}, nil)
	var conflict managedTagConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("renamed legacy mapping was not blocked: %v", err)
	}
}

func TestLifecycleDirectoryBlocksInverseMappingBeforeCreatingTags(t *testing.T) {
	ctx := t.Context()
	db := tagDatabase(t)
	scope := Scope{7, "kb-a", "doc-a"}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a','gov:family:legacy',?,1)`, managedTagID(scope, "gov:state:failed"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/knowledge-bases/kb-a":
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":"kb-a","tenant_id":7,"type":"document"}}`))
		case "GET /api/v1/knowledge-bases/kb-a/tags":
			_, _ = w.Write([]byte(`{"success":true,"data":{"page":1,"page_size":50,"total":0,"data":[]}}`))
		default:
			t.Error("the directory changed after an inverse binding conflict")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := weknora.NewClient(server.URL, "fixture-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	managed := NewManagedStore(NewHTTPStore(client), db, strings.Repeat("k", 32))
	var conflict managedTagConflict
	if _, err := managed.InitializeLifecycleDirectory(ctx, 7, "kb-a"); !errors.As(err, &conflict) {
		t.Fatalf("bad inverse mapping was not blocked: %v", err)
	}
}

func TestClassifiedProjectionIgnoresConcurrentOrdinaryChanges(t *testing.T) {
	t.Run("acknowledged", func(t *testing.T) { checkClassifiedRetry(t, false) })
	t.Run("commit with lost response", func(t *testing.T) { checkClassifiedRetry(t, true) })
}

func checkClassifiedRetry(t *testing.T, loseAck bool) {
	t.Helper()
	const state = "gov:state:active"
	scope := Scope{7, "kb-a", "doc-a"}
	id := managedTagID(scope, state)
	key := strings.Repeat("k", 32)
	var mu sync.Mutex
	var applied bool
	var ensures, updates int
	native := func(id, name string) map[string]any {
		return map[string]any{"id": id, "name": name, "tenant_id": 7, "knowledge_base_id": "kb-a"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		send := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data}) }
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/knowledge-bases/kb-a/tags/governance/ensure":
			ensures++
			if r.Header.Get("X-AgentRAG-Native-Tag-Key") != key || r.Header.Get("X-AgentRAG-Bridge-Version") != "1" {
				t.Error("missing operation credential or version")
			}
			send(native(id, state))
		case "GET /api/v1/knowledge/doc-a/tags/ids":
			tags := []any{native("ordinary-a", "ordinary")}
			if applied {
				tags = append(tags, native("ordinary-b", "concurrent"), native(id, state))
			}
			send(map[string]any{"knowledge_id": "doc-a", "tenant_id": 7, "knowledge_base_id": "kb-a", "tags_verified": true, "tags": tags})
		case "PUT /api/v1/knowledge-bases/kb-a/tags/governance/documents/doc-a":
			updates++
			var body struct {
				Category string   `json:"category"`
				Expected []string `json:"expected_ids"`
				Desired  []string `json:"desired_ids"`
				Fact     string   `json:"fact_version"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Category != "state" || body.Fact != "event-2" || body.Expected == nil || len(body.Expected) != 0 || !sameIDs(body.Desired, []string{id}) {
				t.Errorf("classified request: %+v, %v", body, err)
			}
			applied = true
			if loseAck {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			send(map[string]any{"tag_ids": []string{id}})
		default:
			t.Errorf("unexpected native request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := weknora.NewClient(server.URL, "api-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	db := tagDatabase(t)
	managed := NewManagedStore(NewHTTPStore(client), db, key)
	w, err := NewWriter(managed, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	mapping := NewMapping(db, managed)
	for attempt := range 2 {
		err := w.applyIntent(context.Background(), scope, "gov:state:", "outbox-1", func(ctx context.Context) ([]Tag, string, error) {
			tag, err := mapping.Resolve(ctx, scope, state)
			return []Tag{tag}, "event-2", err
		})
		if loseAck && attempt == 0 {
			var failure *weknora.UpstreamError
			if !errors.As(err, &failure) || failure.Status != http.StatusServiceUnavailable {
				t.Fatalf("first write must surface the lost response: %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if ensures != 2 || updates != 1 {
		t.Fatalf("ensure calls=%d, delta writes=%d", ensures, updates)
	}
}
