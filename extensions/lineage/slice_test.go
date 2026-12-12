package lineage

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

func TestReadOnlySliceRequiresCurrentNativeFieldsAndMakesNoLedgerEntries(t *testing.T) {
	ctx := t.Context()
	_, db, _, _ := registryFixture(t)
	eligible := func() Components {
		f := componentFixture(t)
		f.Snapshot.HeaderFields["enable_status"] = sha([]byte(`"enabled"`))
		f.Snapshot.HeaderHash = headerDigest(f.Snapshot.HeaderFields)
		fields := f.ChunkFields["chunk"]
		fields["is_enabled"] = sha([]byte("true"))
		fields["index_status"] = sha([]byte(`"ready"`))
		f.Snapshot.Chunks[0].FieldsHash = headerDigest(fields)
		f.Snapshot.RootHash = rootDigest(f.Snapshot)
		return f
	}
	fixture := eligible()
	var offline atomic.Bool
	native := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("native write attempted")
		}
		if offline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var data any = fixture.Snapshot
		if r.URL.Query().Get("view") == "components-v1" {
			data = fixture
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	}))
	defer native.Close()
	client, err := weknora.NewClient(native.URL, "fixture-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewHTTPReader(client, []string{"kb"})
	if err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry(db, reader)
	verifier := NewComponentVerifier(reader, registry)
	key := strings.Repeat("k", 32)
	gate := strings.Repeat("g", 32)
	runs := provenance.NewRuns(db, verifier, NewAuthority(registry, nil), []byte(key))
	handler := provenance.NewHTTPServer(runs, provenance.New(db, NewAuthority(registry, runs)), key, []provenance.Scope{fixtureScope}).WithBeforeGenerateKey(gate)
	evidence := provenance.InputEvidence{DocumentID: "doc", ChunkID: "chunk", Field: "content", ValueHash: fixture.ChunkFields["chunk"]["content"]}
	call := func(want int, auth string, s provenance.Scope, f provenance.InputEvidence) provenance.SliceResult {
		t.Helper()
		q := provenance.HTTPRequest{RequestID: "fixture", Scope: s, Slice: &provenance.SliceRequest{Query: "effective rule", Question: "effective rule", Inputs: []provenance.InputEvidence{f}}}
		data, _ := json.Marshal(q)
		req := httptest.NewRequest("POST", "/bridge/check-evidence-slice", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("X-AgentRAG-Bridge-Version", "1")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			_, e := runs.CheckSlice(ctx, s, *q.Slice)
			t.Fatalf("slice HTTP %d want %d, error %v", w.Code, want, e)
		}
		var env struct {
			Data provenance.SliceResult `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}
	call(401, key, fixtureScope, evidence)
	call(403, gate, provenance.Scope{TenantID: 7, KnowledgeBaseID: "absent"}, evidence)
	call(403, gate, fixtureScope, evidence) // not registered; a check must not create the first version
	n := func(table string) int {
		t.Helper()
		var count int
		if err := db.View(ctx, func(tx *sql.Tx) error { return tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count) }); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if n("ext_document_version") != 0 {
		t.Fatal("read-only check registered a version")
	}
	ver, err := registry.Refresh(ctx, fixtureScope, "doc")
	if err != nil {
		t.Fatal(err)
	}
	out := call(200, gate, fixtureScope, evidence)
	if out.Status != "checked_no_match" || out.Versions["doc"] != ver.ID || len(out.CorrectionItems) != 0 {
		t.Fatalf("wrong verified no-match: %+v", out)
	}
	wrong := evidence
	wrong.ValueHash = sha([]byte(`"different"`))
	call(403, gate, fixtureScope, wrong)
	// A current input hash is insufficient when a different field changed the document root.
	old := fixture
	fixture = eligible()
	fixture.Snapshot.HeaderFields["file_name"] = sha([]byte(`"renamed"`))
	fixture.Snapshot.HeaderHash = headerDigest(fixture.Snapshot.HeaderFields)
	fixture.Snapshot.RootHash = rootDigest(fixture.Snapshot)
	call(403, gate, fixtureScope, evidence)
	fixture = old
	// Record one approved correction in the disposable fixture using its actual version.
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		for _, sql := range []string{
			"INSERT INTO ext_feedback_events VALUES('7','kb','review','manual','review','',0,'now')",
			"INSERT INTO ext_feedback_staging VALUES('7','kb','review','review','Use five working days','medium','active',3,'now')",
			"INSERT INTO ext_qa_feedback(tenant_id,knowledge_base_id,feedback_id,submitted_at,rating,reason,text,submitted_context,citation_chunks,feedback_anchor,status,revision) VALUES('7','kb','review','now','correction','','','{}','[]','{}','approved',2)",
			"INSERT INTO ext_feedback_guidances VALUES('7','kb','review','review','feedback','review','Use five working days',0.75,'active',1,'now')",
		} {
			if _, e := tx.Exec(sql); e != nil {
				return e
			}
		}
		_, e := tx.Exec("INSERT INTO ext_feedback_corrections VALUES('7','kb','review','doc',?,'chunk',0,?,'Five working days','effective rule','2020-01-01T00:00:00Z','2020-01-02T00:00:00Z',NULL)", ver.ID, fixture.Snapshot.Chunks[0].ContentHash)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	currentMode := func(want string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"request_id": "current", "scope": fixtureScope, "slice": map[string]any{
			"query": "effective rule", "question": "effective rule", "inputs": []provenance.InputEvidence{evidence}, "grants": []any{map[string]any{"kb": "kb", "whole": true}},
		}})
		r := httptest.NewRequest("POST", "/bridge/check-evidence-slice", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+gate)
		r.Header.Set("X-AgentRAG-Bridge-Version", "1")
		r.Header.Set("X-LanRAG-Current-Evidence", "1")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var out struct {
			Data provenance.SliceResult `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || !out.Data.CurrentEvidence || out.Data.Status != want || out.Data.Versions["doc"] != ver.ID ||
			(want == "applied") != (len(out.Data.CorrectionItems) == 1) {
			t.Fatalf("wrong current-mode correction status %d: %s", w.Code, w.Body.String())
		}
	}
	currentMode("applied")
	applied := call(200, gate, fixtureScope, evidence)
	if applied.Status != "applied" || len(applied.CorrectionItems) != 1 || applied.CorrectionItems[0].VersionID != ver.ID || !strings.Contains(applied.CorrectionContent, "Five working days") {
		t.Fatalf("lost reviewed correction: %+v", applied)
	}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, e := tx.Exec(`UPDATE ext_qa_feedback SET feedback_anchor='{"applies_project":"Alpha"}' WHERE feedback_id='review'`)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	currentMode("project_required")
	if missing := call(200, gate, fixtureScope, evidence); missing.Status != "project_required" || len(missing.CorrectionItems) != 0 {
		t.Fatalf("missing project conflated with no match: %+v", missing)
	}
	offline.Store(true)
	call(503, gate, fixtureScope, evidence)
	for _, table := range []string{"ext_provenance_runs", "ext_provenance_steps", "ext_provenance_inputs", "ext_guidance_calls"} {
		if n(table) != 0 {
			t.Fatalf("read-only verification wrote %s", table)
		}
	}
	if n("ext_document_version") != 1 {
		t.Fatal("slice check changed an immutable version")
	}
}
