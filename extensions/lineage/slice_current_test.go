package lineage

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

func currentSliceHash(v any) string { b, _ := json.Marshal(v); return sha(b) }
func currentSliceFixture(t *testing.T, id string) Components {
	t.Helper()
	c := componentFixture(t)
	h := c.Snapshot.HeaderFields
	h["enable_status"] = currentSliceHash("enabled")
	h["file_hash"] = currentSliceHash("file:" + id)
	h["title"] = currentSliceHash("title:" + id)
	h["file_name"] = currentSliceHash(id + ".txt")
	h["channel"] = currentSliceHash("web")
	h["metadata"] = currentSliceHash(nil)
	if id == "disabled" {
		h["enable_status"] = currentSliceHash("disabled")
	}
	if id == "processing" {
		h["parse_status"] = currentSliceHash("processing")
	}
	if id == "import" {
		h["metadata"] = currentSliceHash(map[string]string{"is_attachment": "true"})
	}
	if id == "metadata" {
		h["channel"] = currentSliceHash("api")
		h["metadata"] = currentSliceHash([]byte(`{"topic":"internal"}`))
	}
	if id == "draft" {
		h["channel"] = currentSliceHash("agentrag-revision-test")
	}
	f := c.ChunkFields["chunk"]
	f["is_enabled"] = currentSliceHash(true)
	f["index_status"] = currentSliceHash("ready")
	f["content_revision"] = currentSliceHash(0)
	f["chunk_type"] = currentSliceHash("text")
	if id == "summary" {
		f["chunk_type"] = currentSliceHash("summary")
	}
	if id == "unready" {
		f["index_status"] = currentSliceHash("pending")
	}
	c.Snapshot.DocumentID = id
	c.Snapshot.HeaderHash = headerDigest(h)
	c.Snapshot.Chunks[0].ID = "c-" + id
	c.Snapshot.Chunks[0].FieldsHash = headerDigest(f)
	c.ChunkFields = map[string]map[string]string{"c-" + id: f}
	c.Snapshot.RootHash = rootDigest(c.Snapshot)
	return c
}
func currentSliceInputs(id string) []provenance.InputEvidence {
	fs := []provenance.InputEvidence{}
	for _, f := range []struct {
		field string
		value any
		chunk string
	}{{"content", "body", "c-" + id}, {"content_revision", 0, "c-" + id}, {"title", "title:" + id, ""}, {"file_name", id + ".txt", ""}} {
		fs = append(fs, provenance.InputEvidence{DocumentID: id, Field: f.field, ChunkID: f.chunk, ValueHash: currentSliceHash(f.value)})
	}
	if id == "badbody" {
		fs[0].ValueHash = currentSliceHash("edited")
	}
	if id == "badrev" {
		fs[1].ValueHash = currentSliceHash(1)
	}
	return fs
}
func TestCurrentSliceAuthenticatedIsolatedAndReadOnly(t *testing.T) {
	ctx := t.Context()
	old, db, fixture, _ := registryFixture(t)
	scope := fixtureScope
	bad := strings.Fields("broken orphan legacy withdrawn expired future forbidden unavailable disabled unready deleted processing missing import draft badbody badrev summary moved")
	ids := append([]string{"doc", "pin", "review", "metadata"}, bad...)
	comps := map[string]Components{}
	for _, id := range ids {
		comps[id] = currentSliceFixture(t, id)
		if id == "doc" || id == "missing" {
			continue
		}
		state := lifecycle.Active
		if id == "withdrawn" {
			state = lifecycle.Stale
		}
		_, e := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "e-" + id, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: id, ToState: state, Reason: "fixture", OccurredAt: time.Now()})
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []string{"pin", "moved"} {
		fixture.snapshot = comps[id].Snapshot
		if _, e := old.Refresh(ctx, scope, id); e != nil {
			t.Fatal(e)
		}
	}
	moved := comps["moved"]
	moved.Snapshot.HeaderFields["description"] = currentSliceHash("replaced")
	moved.Snapshot.HeaderHash = headerDigest(moved.Snapshot.HeaderFields)
	moved.Snapshot.RootHash = rootDigest(moved.Snapshot)
	comps["moved"] = moved
	if e := db.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO ext_document_annotations VALUES('7','kb','review',1,NULL,NULL,'2000-01-01T00:00:00Z','{}'),('7','kb','expired',1,NULL,'2000-01-01T00:00:00Z',NULL,'{}'),('7','kb','future',1,'2099-01-01T00:00:00Z',NULL,NULL,'{}')`,
			`INSERT INTO ext_document_availability VALUES('7','kb','deleted','deleted','2026-12-12T12:00:00Z','synthetic')`,
			`INSERT INTO ext_lineage_node VALUES('nodeB','7','kb','document_version','broken','now'),('nodeO','7','kb','document_version','orphan','now')`,
			`INSERT INTO ext_document_version_family VALUES('familyB','7','kb','broken','','nodeB','nodeB',1,'now','now')`,
			`INSERT INTO ext_document_version VALUES('nodeB','7','kb','familyB','broken',hex(zeroblob(32)),1,'e-broken','','fixture','now')`,
			`INSERT INTO ext_provenance_sources VALUES('7','kb','legacy','old-v',hex(zeroblob(32)),1,'e-legacy',hex(zeroblob(32)))`,
			`INSERT INTO ext_provenance_source_heads VALUES('7','kb','legacy',1,'old-v',1)`,
		} {
			if _, e := tx.Exec(q); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/api/v1/knowledge/batch" {
			var rows []any
			for _, id := range r.URL.Query()["ids"] {
				d := map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": "kb", "file_hash": "file:" + id, "title": "title:" + id, "channel": "web", "parse_status": "completed", "enable_status": "enabled"}
				switch id {
				case "metadata":
					d["channel"] = "api"
					d["metadata"] = map[string]string{"topic": "internal"}
				case "import":
					d["metadata"] = map[string]string{"is_attachment": "true", "parent_document_id": "pin"}
				case "draft":
					d["channel"] = "agentrag-revision-test"
				}
				rows = append(rows, d)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows})
			return
		}
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/source-snapshot") {
			t.Error("unexpected remote request")
			w.WriteHeader(400)
			return
		}
		id := path.Base(path.Dir(r.URL.Path))
		if id == "forbidden" {
			w.WriteHeader(403)
			return
		}
		if id == "unavailable" {
			w.WriteHeader(503)
			return
		}
		c, ok := comps[id]
		if !ok {
			w.WriteHeader(404)
			return
		}
		if r.URL.Query().Get("view") != "components-v1" || r.URL.Query().Get("chunk_ids") != "c-"+id {
			t.Error("scope widened")
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": c})
	}))
	defer srv.Close()
	cl, e := weknora.NewClient(srv.URL, "synthetic", 7)
	if e != nil {
		t.Fatal(e)
	}
	reader, e := NewHTTPReader(cl, []string{"kb"})
	if e != nil {
		t.Fatal(e)
	}
	reg := NewRegistry(db, reader)
	v := NewComponentVerifier(reader, reg)
	runs := provenance.NewRuns(db, v, NewAuthority(reg, nil), []byte(strings.Repeat("k", 32)))
	counts := func() (n [5]int) {
		if err := db.View(ctx, func(tx *sql.Tx) error {
			return tx.QueryRow(`SELECT (SELECT count(*) FROM ext_document_version),(SELECT count(*) FROM ext_source_snapshot_evidence),(SELECT count(*) FROM ext_lineage_audit),(SELECT count(*) FROM ext_provenance_runs),(SELECT count(*) FROM ext_guidance_calls)`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4])
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	before := counts()

	key := strings.Repeat("g", 32)
	gate := provenance.NewHTTPServer(runs, provenance.New(db, NewAuthority(reg, runs)), strings.Repeat("k", 32), []provenance.Scope{scope}).WithBeforeGenerateKey(key)
	type response struct {
		Current  bool              `json:"current_evidence"`
		Status   string            `json:"status"`
		Versions map[string]string `json:"versions"`
		Live     []string          `json:"current_document_ids"`
		Skipped  []string          `json:"unavailable_document_ids"`
		Omitted  []string          `json:"omitted_ancillary_document_ids"`
	}
	grants := []any{map[string]any{"kb": "kb", "whole": true}}
	check := func(t *testing.T, want int, headers []string, auth string, allowed []any, names ...string) response {
		t.Helper()
		var inputs []provenance.InputEvidence
		for _, id := range names {
			fs := currentSliceInputs(id)
			if id == "no-revision" {
				fs = currentSliceInputs("doc")[:1]
			}
			inputs = append(inputs, fs...)
		}
		body, _ := json.Marshal(map[string]any{"request_id": "test", "scope": scope, "slice": map[string]any{"question": "effective rule", "query": "effective rule", "inputs": inputs, "grants": allowed}})
		req := httptest.NewRequest("POST", "/bridge/check-evidence-slice", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("X-AgentRAG-Bridge-Version", "1")
		for _, val := range headers {
			req.Header.Add("X-LanRAG-Current-Evidence", val)
		}
		w := httptest.NewRecorder()
		gate.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%v: HTTP %d want %d: %s", names, w.Code, want, w.Body.String())
		}
		var env struct {
			Data response `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}
	opt := []string{"1"}
	t.Run("same KB partial", func(t *testing.T) {
		x := check(t, 200, opt, key, grants, ids...)
		slices.Sort(bad)
		if !x.Current || x.Status != "checked_no_match" || len(x.Versions) != 1 || x.Versions["pin"] == "" || !slices.Equal(x.Live, []string{"doc", "metadata", "review"}) || !slices.Equal(x.Skipped, bad) || len(x.Omitted) != 0 {
			t.Fatalf("unexpected partition: %+v", x)
		}
	})
	t.Run("legacy stays strict", func(t *testing.T) {
		x := check(t, 200, nil, key, nil, "pin")
		if x.Current || x.Versions["pin"] == "" || x.Live != nil || x.Skipped != nil {
			t.Fatalf("legacy result changed: %+v", x)
		}
		check(t, 403, nil, key, grants, "pin", "doc")
		check(t, 403, []string{"1", "1"}, key, grants, "doc")
		check(t, 403, []string{"2"}, key, grants, "doc")
	})
	t.Run("scope required", func(t *testing.T) {
		check(t, 401, opt, "wrong", grants, "doc")
		check(t, 403, opt, key, nil, "doc")
		check(t, 403, opt, key, []any{map[string]any{"kb": "kb", "docs": []string{"pin"}}}, "doc")
		check(t, 403, opt, key, grants, "no-revision")
		check(t, 403, opt, key, grants, "withdrawn", "missing")
		check(t, 503, opt, key, grants, "unavailable")
	})
	t.Run("corrections off", func(t *testing.T) {
		gate.WithCorrectionKBs([]string{})
		check(t, 403, nil, key, grants, "pin")
		x := check(t, 200, opt, key, []any{map[string]any{"kb": "kb", "docs": []string{"doc"}}}, "doc")
		if !x.Current || x.Status != "checked_no_match" || x.Versions == nil || len(x.Versions) != 0 || !slices.Equal(x.Live, []string{"doc"}) {
			t.Fatalf("invalid current-only: %+v", x)
		}
		x = check(t, 200, opt, key, grants, "pin", "doc")
		if x.Versions["pin"] == "" || len(x.Live) != 1 {
			t.Fatalf("optional projection dropped current sources: %+v", x)
		}
	})
	if after := counts(); before != after {
		t.Fatalf("unexpected write: %v->%v", before, after)
	}
}
