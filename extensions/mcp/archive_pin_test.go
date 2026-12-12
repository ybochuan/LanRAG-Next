package mcp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// Build the component proof independently of the MCP implementation.
func archiveComponents(body string) lineage.Components {
	digest := func(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
	fields := func(keys string, m map[string]string) string {
		names := strings.Fields(keys)
		sort.Strings(names)
		var pairs [][2]string
		for _, k := range names {
			if m[k] == "" {
				m[k] = digest(nil)
			}
			pairs = append(pairs, [2]string{k, m[k]})
		}
		return digest(pairs)
	}
	header := map[string]string{"title": digest("Travel"), "parse_status": digest("completed"), "enable_status": digest("enabled")}
	headHash := fields("type title description source channel parse_status summary_status profile enable_status file_name folder_path file_type file_size file_hash metadata custom_metadata created_at", header)
	chunk := map[string]string{"content": digest(body), "is_enabled": digest(true), "index_status": digest("ready")}
	leafHash := fields("content source_content content_revision index_status chunk_index is_enabled flags status start_at end_at pre_chunk_id next_chunk_id chunk_type parent_chunk_id relation_chunks indirect_relation_chunks metadata content_hash image_info context_header source_locators created_at", chunk)
	s := lineage.Snapshot{Scheme: lineage.Scheme, TenantID: 7, KnowledgeBaseID: "legal", DocumentID: "old", HeaderFields: header, HeaderHash: headHash, Chunks: []lineage.ChunkLeaf{{ID: "old-body", ContentHash: fmt.Sprintf("%x", sha256.Sum256([]byte(body))), FieldsHash: leafHash}}}
	s.RootHash = digest(struct {
		Scheme string              `json:"scheme"`
		Tenant uint64              `json:"tenant_id"`
		KB     string              `json:"knowledge_base_id"`
		Doc    string              `json:"document_id"`
		Header string              `json:"header_hash"`
		Chunks []lineage.ChunkLeaf `json:"chunks"`
	}{s.Scheme, 7, "legal", "old", s.HeaderHash, s.Chunks})
	return lineage.Components{View: "components-v1", Snapshot: s, ChunkFields: map[string]map[string]string{"old-body": chunk}}
}

func TestPinnedArchiveUsesOnlyRetainedAuthorizedVersion(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "native.db")
	db, err := store.Open(ctx, filepath.Join(dir, "ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	native, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	_, err = native.Exec(`CREATE TABLE knowledges (id TEXT,tenant_id INTEGER,knowledge_base_id TEXT,title TEXT,parse_status TEXT,deleted_at DATETIME,channel TEXT DEFAULT 'web');
 CREATE TABLE chunks (id TEXT,tenant_id INTEGER,knowledge_base_id TEXT,knowledge_id TEXT,content TEXT,chunk_index INTEGER,chunk_type TEXT,is_enabled INTEGER,deleted_at DATETIME);`)
	if err != nil {
		t.Fatal(err)
	}
	body := "Travel threshold 50000. " + strings.Repeat("x", 1400)
	for i := 0; i < 11; i++ {
		id, text := fmt.Sprintf("a-decoy-%d", i), "Travel unrelated archived record"
		if i == 9 {
			id, text = "old", body
		}
		if i == 10 {
			id, text = "current", "Travel threshold 100000"
		}
		ls := lifecycle.NewStore(db)
		e := lifecycle.Event{EventID: id + "-a", TenantID: 7, KnowledgeBaseID: "legal", DocumentID: id, ToState: lifecycle.Active, Reason: "test", OccurredAt: time.Now()}
		if _, err = ls.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
		if id != "current" {
			e.EventID, e.FromState, e.ToState = id+"-s", lifecycle.Active, lifecycle.Stale
			if _, err = ls.Append(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = native.Exec(`INSERT INTO knowledges (id,tenant_id,knowledge_base_id,title,parse_status) VALUES(?,7,'legal','Travel','completed')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err = native.Exec(`INSERT INTO chunks VALUES(?,7,'legal',?,?,0,'text',1,NULL)`, id+"-body", id, text); err != nil {
			t.Fatal(err)
		}
	}
	var proof atomic.Pointer[lineage.Components]
	first := archiveComponents(body)
	proof.Store(&first)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/knowledge-bases/legal/knowledge/old/source-snapshot" || proof.Load() == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var data any = proof.Load().Snapshot
		if r.URL.Query().Get("view") == "components-v1" {
			data = proof.Load()
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	}))
	defer upstream.Close()
	client, err := weknora.NewClient(upstream.URL, "fixture-machine-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := lineage.NewHTTPReader(client, []string{"legal"})
	if err != nil {
		t.Fatal(err)
	}
	reg := lineage.NewRegistry(db, reader)
	scope := provenance.Scope{TenantID: 7, KnowledgeBaseID: "legal"}
	v, err := reg.Refresh(ctx, scope, "old")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{DB: db, Key: strings.Repeat("k", 32), Tenant: 7, KBs: []string{"legal", "other"}, NativeDBPath: path, Client: client}
	ask := func(pin any, grant nativeScope) (string, bool) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "search_archived_documents", "arguments": map[string]any{"query": "Travel", "version_id": pin, "_native_scope": grant}}})
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer "+s.Key)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var out struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct{ Text string }
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Result.Content) != 1 {
			t.Fatalf("unexpected tool response %s", w.Body.String())
		}
		return out.Result.Content[0].Text, out.Result.IsError
	}
	grant := nativeScope{Tenant: 7, KBs: []string{"legal"}, WholeKBs: []string{"legal"}}
	exact := func() {
		t.Helper()
		text, failed := ask(v.ID, grant)
		if failed || !strings.HasPrefix(text, archiveNotice) || !strings.Contains(text, "50000") || !strings.Contains(text, `"version_id":"`+v.ID+`"`) || !strings.Contains(text, `"knowledge_base_id":"legal"`) || !strings.Contains(text, "old-body") || strings.Contains(text, "decoy") || strings.Contains(text, "100000") || strings.Contains(text, body) {
			t.Fatalf("wrong pinned result: %.350s", text)
		}
	}
	denied := func(label string, pin any, g nativeScope) {
		t.Helper()
		text, failed := ask(pin, g)
		if !failed || !strings.Contains(text, "历史") || strings.Contains(text, "Travel") || strings.Contains(text, "old-body") || strings.Contains(text, "50000") {
			t.Fatalf("%s: must not fall back to another version: %.200s", label, text)
		}
	}
	exact()
	for _, bad := range []any{nil, 17, "", v.ID[:8], strings.Repeat("d", 32)} {
		denied("invalid or missing exact pin", bad, grant)
	}
	denied("other document", v.ID, nativeScope{Tenant: 7, KBs: []string{"legal"}, IDs: []string{"current"}})
	denied("other KB", v.ID, nativeScope{Tenant: 7, KBs: []string{"other"}, WholeKBs: []string{"other"}})
	denied("other tenant", v.ID, nativeScope{Tenant: 8, KBs: []string{"legal"}, WholeKBs: []string{"legal"}})
	grant.IDs, grant.WholeKBs = []string{"old"}, nil
	exact()
	proof.Store(nil)
	denied("native proof unavailable", v.ID, grant)
	proof.Store(&first)
	if _, err = native.Exec(`UPDATE chunks SET content=content||'different tail' WHERE knowledge_id='old'`); err != nil {
		t.Fatal(err)
	}
	denied("forged bytes outside visible excerpt", v.ID, grant)
	replacement := archiveComponents(body + "different tail")
	proof.Store(&replacement)
	denied("native bytes diverged from registered version", v.ID, grant)
	next, err := reg.Refresh(ctx, scope, "old")
	if err != nil || next.ID == v.ID {
		t.Fatal("new observation", err)
	}
	denied("same document, newer observation", v.ID, grant)
	if _, err = native.Exec(`UPDATE chunks SET deleted_at='2026-12-12' WHERE knowledge_id='old'`); err != nil {
		t.Fatal(err)
	}
	denied("old original unavailable", next.ID, grant)
}
