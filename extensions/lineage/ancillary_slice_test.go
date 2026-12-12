package lineage

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOnlyUnversionedBoundAncillaryCanBeOmittedFromCheckedHTTP(t *testing.T) {
	ctx := t.Context()
	_, db, _, _ := registryFixture(t)
	s := fixtureScope
	ph, ch := strings.Repeat("a", 32), strings.Repeat("b", 32)
	fixtures := map[string]Components{}
	for _, d := range []string{"doc", "peer", "child", "unknown"} {
		c := componentFixture(t)
		c.Snapshot.DocumentID = d
		c.Snapshot.HeaderFields["enable_status"] = sha([]byte(`"enabled"`))
		h := ph
		if d == "child" {
			h = ch
		}
		b, _ := json.Marshal(h)
		c.Snapshot.HeaderFields["file_hash"] = sha(b)
		c.Snapshot.HeaderHash = headerDigest(c.Snapshot.HeaderFields)
		c.ChunkFields["chunk"]["is_enabled"] = sha([]byte("true"))
		c.ChunkFields["chunk"]["index_status"] = sha([]byte(`"ready"`))
		c.Snapshot.Chunks[0].FieldsHash = headerDigest(c.ChunkFields["chunk"])
		c.Snapshot.RootHash = rootDigest(c.Snapshot)
		fixtures[d] = c
		if d != "doc" {
			if _, e := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "e-" + d, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: d, ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now()}); e != nil {
				t.Fatal(e)
			}
		}
	}
	imp, e := db.PrepareAttachmentImport(ctx, 7, "kb", "doc", ph, strings.Repeat("c", 64), ch)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.ClaimAttachmentUpload(ctx, imp); e != nil {
		t.Fatal(e)
	}
	if e = db.BindAttachments(ctx, 7, "kb", "doc", ph, []store.AttachmentBinding{{ImportID: imp, AttachmentID: "child"}}); e != nil {
		t.Fatal(e)
	}
	childHash := ch
	down := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("read-only")
		}
		if r.URL.Path == "/api/v1/knowledge/batch" {
			if down {
				w.WriteHeader(503)
				return
			}
			rows := []map[string]any{}
			for _, id := range r.URL.Query()["ids"] {
				m := map[string]string{}
				h := ph
				if id == "child" {
					m = map[string]string{"is_attachment": "true", "parent_document_id": "doc", "attachment_import_id": imp}
					h = childHash
				}
				rows = append(rows, map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": "kb", "parse_status": "completed", "enable_status": "enabled", "file_hash": h, "metadata": m})
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows})
			return
		}
		parts := strings.Split(r.URL.Path, "/")
		layer := fixtures[parts[len(parts)-2]]
		var v any = layer.Snapshot
		if r.URL.Query().Get("view") != "" {
			v = layer
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": v})
	}))
	defer api.Close()
	client, e := weknora.NewClient(api.URL, "fixture", 7)
	if e != nil {
		t.Fatal(e)
	}
	rd, e := NewHTTPReader(client, []string{"kb"})
	if e != nil {
		t.Fatal(e)
	}
	reg := NewRegistry(db, rd)
	for _, id := range []string{"doc", "peer"} {
		if _, e = reg.Refresh(ctx, s, id); e != nil {
			t.Fatal(e)
		}
	}
	auth := NewAuthority(reg, nil)
	key := strings.Repeat("s", 32)
	runs := provenance.NewRuns(db, NewComponentVerifier(rd, reg), auth, []byte(key))
	srv := provenance.NewHTTPServer(runs, provenance.New(db, auth), key, []provenance.Scope{s}).WithBeforeGenerateKey(key)
	current, forms := false, false
	call := func(ids []string, allow bool, bad string, want int) map[string]any {
		t.Helper()
		var fs []provenance.InputEvidence
		for _, id := range ids {
			h := fixtures[id].ChunkFields["chunk"]["content"]
			if bad == id {
				h = strings.Repeat("0", 64)
			}
			fs = append(fs, provenance.InputEvidence{DocumentID: id, ChunkID: "chunk", Field: "content", ValueHash: h})
		}
		body, _ := json.Marshal(map[string]any{"request_id": "rq", "scope": s, "slice": map[string]any{"query": "invoices reimbursement", "question": "invoices reimbursement", "inputs": fs, "grants": []map[string]any{{"kb": "kb", "whole": true}}}})
		r := httptest.NewRequest("POST", "/bridge/check-evidence-slice", bytes.NewReader(body))
		if current {
			r.Header.Set("X-LanRAG-Current-Evidence", "1")
		}
		if forms {
			r.Header.Set("X-AgentRAG-Parent-Checklist", "1")
		}
		if allow {
			r.Header.Set("X-AgentRAG-Allow-Ancillary-Omission", "1")
		}
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("X-AgentRAG-Bridge-Version", "1")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("ids %v opt %v bad %q: HTTP %d want %d: %s", ids, allow, bad, w.Code, want, w.Body.String())
		}
		var o struct {
			Data map[string]any `json:"data"`
		}
		json.Unmarshal(w.Body.Bytes(), &o)
		return o.Data
	}
	ids := []string{"doc", "peer", "child"}
	out := call(ids, true, "", 200)
	vv := out["versions"].(map[string]any)
	omit := out["omitted_ancillary_document_ids"].([]any)
	if len(omit) != 1 || omit[0] != "child" || len(vv) != 2 || vv["doc"] == nil || vv["peer"] == nil || vv["child"] != nil {
		t.Fatal(out)
	}

	// The negotiated protocol does not turn an attachment into current text.
	// Only a verified omission and an internal "unavailable" can differ.
	current = true
	partition := func(allow bool, bad, bucket string) {
		t.Helper()
		o := call(ids, allow, bad, 200)
		v := o["versions"].(map[string]any)
		skipped, _ := o[bucket].([]any)
		if len(v) != 2 || v["doc"] == nil || v["peer"] == nil || o["current_document_ids"] != nil || len(skipped) != 1 || skipped[0] != "child" {
			t.Fatal(o)
		}
	}
	partition(true, "", "omitted_ancillary_document_ids")
	partition(false, "", "unavailable_document_ids")
	partition(true, "child", "unavailable_document_ids")
	forms = true
	partition(false, "child", "omitted_ancillary_document_ids")
	forms = false
	down = true
	partition(true, "", "unavailable_document_ids")
	down = false
	current = false
	call(ids, false, "", 403)
	forms = true
	call(ids, false, "child", 200)
	call(ids, false, "doc", 403)
	call([]string{"child"}, false, "", 403)
	call([]string{"peer", "child"}, false, "", 403)
	forms = false
	call(ids, true, "child", 403)
	call([]string{"child"}, true, "", 403)
	call([]string{"peer", "child"}, true, "", 403)
	call([]string{"doc", "unknown"}, true, "", 403)
	down = true
	call(ids, true, "", 503)
	down = false
	childHash = ph
	call(ids, true, "", 403)
	childHash = ch
	if e := db.Write(ctx, func(tx *sql.Tx) error {
		_, e := tx.Exec("insert into ext_qa_feedback(tenant_id,knowledge_base_id,feedback_id,submitted_at,rating,reason,text,submitted_context,citation_chunks,feedback_anchor,status,revision) values('7','kb','critical','now','correction','','','{}','[]',json_object('document_id','child','applies_project','Apollo'),'approved',2)")
		return e
	}); e != nil {
		t.Fatal(e)
	}
	call(ids, true, "", 403)

	// A stale registered supplementary notice must never take the missing-version exception.
	if e := db.Write(ctx, func(tx *sql.Tx) error {
		_, e := tx.Exec("delete from ext_qa_feedback where feedback_id='critical'")
		return e
	}); e != nil {
		t.Fatal(e)
	}
	version, e := reg.Refresh(ctx, s, "child")
	if e != nil {
		t.Fatal(e)
	}
	if e := db.Write(ctx, func(tx *sql.Tx) error {
		if _, e := tx.Exec("insert into ext_supplement_declarations values('fixture-decl','7','kb','child',1,?,'e-child','actor','op',?,'active','2026-11-01T00:00:00Z')", version.ID, strings.Repeat("a", 64)); e != nil {
			return e
		}
		if _, e := tx.Exec("insert into ext_supplement_parents values('fixture-decl','7','kb','child','doc',?,'event')", vv["doc"]); e != nil {
			return e
		}
		_, e := tx.Exec("insert into ext_supplement_current values('7','kb','child',1,'fixture-decl')")
		return e
	}); e != nil {
		t.Fatal(e)
	}
	// Actual current doc exists but a different native source root now underlies this hit.
	c := fixtures["child"]
	c.Snapshot.HeaderFields["description"] = sha([]byte(`"changed"`))
	c.Snapshot.HeaderHash = headerDigest(c.Snapshot.HeaderFields)
	c.Snapshot.RootHash = rootDigest(c.Snapshot)
	fixtures["child"] = c
	call(ids, true, "", 403)
	// A broken join (missing stored snapshot) must not be treated as no registered family.
	if e := db.Write(ctx, func(tx *sql.Tx) error {
		_, e := tx.Exec("delete from ext_source_snapshot_evidence where version_node_id=?", version.ID)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	call(ids, true, "", 403)
	current = true
	partition(true, "", "unavailable_document_ids")
}
