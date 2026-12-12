package business

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/mcp"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// The read-only routing call must not enlist a model run or mint a copy permit.
type unusedRelationProofs struct {
	provenance.InputVerifier
	provenance.Authority
}

const semanticsHeader = "X-LanRAG-Relation-Semantics"

func answerTargets(t *testing.T, db *store.DB, anchor, docs string, optIn ...string) ([]map[string]any, bool) {
	t.Helper()
	v := answerReceipt(t, db, anchor, docs, optIn...)
	return v.Targets, v.Truncated
}

type roleReceipt struct {
	Targets   []map[string]any
	Truncated bool
	Roles     []map[string]string `json:"source_roles"`
}

func answerReceipt(t *testing.T, db *store.DB, anchor, docs string, optIn ...string) roleReceipt {
	t.Helper()
	const key = "test-related-bridge-key-not-a-secret"
	unused := unusedRelationProofs{}
	scope := provenance.Scope{TenantID: 7, KnowledgeBaseID: "kb"}
	s := provenance.NewHTTPServer(provenance.NewRuns(db, unused, unused, []byte(key)), provenance.New(db, unused), key, []provenance.Scope{scope, {TenantID: 7, KnowledgeBaseID: "kb2"}})
	body := fmt.Sprintf(`{"request_id":"check-qa","scope":{"tenant_id":7,"knowledge_base_id":"kb"},"related":{"document":%q,"version":"version-%s","grants":[{"kb":"kb",%s}]}}`, anchor, anchor, docs)
	req := httptest.NewRequest("POST", "/provenance/answer-related-targets", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-AgentRAG-Bridge-Version", "1")
	for _, h := range optIn {
		if h == "roles" {
			req.Header.Add("X-LanRAG-Relation-Roles", "1")
		} else {
			req.Header.Add(semanticsHeader, h)
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var response struct {
		Data roleReceipt
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatalf("related endpoint: %d %s", w.Code, w.Body)
	}
	return response.Data
}

func runRelation(t *testing.T, s *Service, c Command) Result {
	t.Helper()
	v, err := s.Execute(t.Context(), c)
	if err != nil {
		t.Fatalf("%s: %v", c.Action, err)
	}
	return v
}

func updateRelationFixture(t *testing.T, db *store.DB, q string) {
	t.Helper()
	if err := db.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
		t.Fatal(err)
	}
}

const wholeLibrary = `"whole":true`

func TestAnswerClauseRoutesOnlyReviewedBoundPins(t *testing.T) {
	for _, kind := range []string{"exception_to", "conflicts_with"} {
		t.Run(kind, func(t *testing.T) {
			s, db, c := clauseFixture(t, kind)
			draft := runRelation(t, s, c)
			if v, _ := answerTargets(t, db, "target", wholeLibrary, "1"); len(v) != 0 {
				t.Fatal("unreviewed", v)
			}
			confirm := cmd("clause_confirm", "confirm")
			confirm.ID, confirm.ExpectedRevision = draft.ID, draft.Revision
			active := runRelation(t, s, confirm)
			for _, opt := range [][]string{nil, {"1", "1"}, {"0"}} {
				if v, _ := answerTargets(t, db, "target", wholeLibrary, opt...); len(v) != 0 {
					t.Fatal("legacy contract changed", v)
				}
			}
			if v, partial := answerTargets(t, db, "target", `"docs":["target"]`, "1"); len(v) != 0 || partial {
				t.Fatal("document fence", v)
			}
			check := func(anchor, other, dir, resolution string) {
				t.Helper()
				v, partial := answerTargets(t, db, anchor, wholeLibrary, "1")
				if partial || len(v) != 1 {
					t.Fatalf("targets=%v partial=%v", v, partial)
				}
				p := v[0]
				peer := p["target"].(map[string]any)
				if p["kind"] != kind || p["direction"] != dir || peer["knowledge_base_id"] != "kb" || peer["document_id"] != other || peer["version_id"] != "version-"+other || p["relation_id"] != active.ID || p["revision"] != float64(active.Revision) || p["anchor_chunk_id"] != anchor+"-clause" || p["target_chunk_id"] != other+"-clause" || p["applies_when"] != c.Payload.AppliesWhen {
					t.Fatal("bad routing", p)
				}
				if resolution == "" && (p["resolution"] != nil || p["decision_note"] != nil) {
					t.Fatal("unreviewed decision", p)
				}
				if resolution != "" && (p["resolution"] != resolution || p["decision_note"] != "Annual cases only") {
					t.Fatal("decision", p)
				}
			}
			check("target", "source", "incoming", "")
			check("source", "target", "outgoing", "")
			if kind == "conflicts_with" {
				decision := cmd("clause_resolve", "decision")
				decision.ID, decision.ExpectedRevision = active.ID, active.Revision
				decision.Payload = Payload{Resolution: "prefer_source", Text: "  Annual cases only  "}
				active = runRelation(t, s, decision)
				check("target", "source", "incoming", "prefer_source")
				check("source", "target", "outgoing", "prefer_source")
				updateRelationFixture(t, db, "UPDATE ext_clause_relations SET resolution='prefer_target'")
				if v, _ := answerTargets(t, db, "target", wholeLibrary, "1"); len(v) != 0 {
					t.Fatal("altered decision", v)
				}
				updateRelationFixture(t, db, "UPDATE ext_clause_relations SET resolution='prefer_source'")
			}
			revoke := cmd("clause_revoke", "revoke")
			revoke.ID, revoke.ExpectedRevision = active.ID, active.Revision
			runRelation(t, s, revoke)
			if v, _ := answerTargets(t, db, "target", wholeLibrary, "1"); len(v) != 0 {
				t.Fatal("revoked", v)
			}
		})
	}
}

func TestAnswerClauseSuppressesStaleAndUnavailableEnds(t *testing.T) {
	s, db, c := clauseFixture(t, "exception_to")
	draft := runRelation(t, s, c)
	confirm := cmd("clause_confirm", "confirm")
	confirm.ID, confirm.ExpectedRevision = draft.ID, draft.Revision
	runRelation(t, s, confirm)
	check := func(n int) {
		t.Helper()
		for _, doc := range []string{"source", "target"} {
			if v, _ := answerTargets(t, db, doc, wholeLibrary, "1"); len(v) != n {
				t.Fatalf("%s expected %d, got %v", doc, n, v)
			}
		}
	}
	check(1)
	updateRelationFixture(t, db, "UPDATE ext_clause_relations SET applies_when='Always'")
	check(0)
	updateRelationFixture(t, db, "UPDATE ext_clause_relations SET applies_when='During annual review'")
	check(1)
	updateRelationFixture(t, db, "INSERT INTO ext_document_availability VALUES(7,'kb','source','missing','','test')")
	check(0)
	updateRelationFixture(t, db, "UPDATE ext_document_availability SET status='active'; UPDATE ext_document_version_family SET current_version_node_id='version-target' WHERE document_id='source'")
	check(0)
	updateRelationFixture(t, db, "UPDATE ext_document_version_family SET current_version_node_id='version-source' WHERE document_id='source'")
	check(1)
	updateRelationFixture(t, db, `UPDATE ext_source_snapshot_evidence SET snapshot_json=json_set(snapshot_json,'$.chunks[0].content_hash',printf('%064d',0)) WHERE version_node_id='version-target'`)
	check(0)
}

func TestAnswerNavigationAndBoundedRouting(t *testing.T) {
	s, db, _, _ := repealFixture(t)
	for _, kind := range []string{"implements", "template_for", "reading_note", "explains_more", "cites"} {
		c := cmd("relation_declare", "declare-"+kind)
		c.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EdgeType: kind}
		runRelation(t, s, c)
	}
	if v, _ := answerTargets(t, db, "target", wholeLibrary); len(v) > 0 {
		t.Fatal("legacy contract changed", v)
	}
	v, partial := answerTargets(t, db, "target", wholeLibrary, "1")
	if partial || len(v) != 2 || v[0]["kind"] != "implements" || v[1]["kind"] != "template_for" {
		t.Fatal("unexpected peers", v)
	}
	for _, p := range v {
		if p["direction"] != "incoming" || p["revision"] != float64(1) || p["relation_id"] == nil || p["applies_when"] != nil || p["resolution"] != nil {
			t.Fatal("invalid metadata", p)
		}
	}
	if v, _ := answerTargets(t, db, "target", `"docs":["target"]`, "1"); len(v) != 0 {
		t.Fatal("document fence", v)
	}
	updateRelationFixture(t, db, `INSERT INTO ext_lineage_node VALUES('other-version','7','other','document_version','target','');
        UPDATE ext_document_relations SET target_knowledge_base_id='other',target_version_id='other-version' WHERE edge_type='implements'`)
	if v, _ := answerTargets(t, db, "source", wholeLibrary, "1"); len(v) != 1 || v[0]["kind"] != "template_for" || v[0]["direction"] != "outgoing" {
		t.Fatal("cross-library link", v)
	}
	updateRelationFixture(t, db, "DELETE FROM ext_business_audit WHERE action='relation_declare'")
	if v, _ := answerTargets(t, db, "target", wholeLibrary, "1"); len(v) > 0 {
		t.Fatal("unaudited declaration", v)
	}
}

func TestMCPAnswerClauseIsAnAuthorizedLeadOnly(t *testing.T) {
	s, db, c := clauseFixture(t, "conflicts_with")
	draft := runRelation(t, s, c)
	confirm := cmd("clause_confirm", "confirm")
	confirm.ID, confirm.ExpectedRevision = draft.ID, draft.Revision
	runRelation(t, s, confirm)
	request := mcpRoleRequest(t, db, "target")
	if got := request(`"knowledge_ids":["target"]`); strings.Contains(got, "conflicts_with") {
		t.Fatal("MCP escaped selection", got)
	}
	if got := request(`"whole_kb_ids":["kb"]`); !strings.Contains(got, `"edge_type":"conflicts_with"`) || !strings.Contains(got, `"review_status":"awaiting_resolution"`) || strings.Contains(got, c.Payload.AppliesWhen) || strings.Contains(got, "-clause") {
		t.Fatal("MCP must return a discovery hint, not the clause", got)
	}
}

func TestAnswerRelationBudgetAndGrantPrecedence(t *testing.T) {
	s, db, c := clauseFixture(t, "exception_to")
	for i := 0; i < 5; i++ {
		chunk := fmt.Sprintf("target-clause-%d", i)
		hash := textHash(chunk)
		updateRelationFixture(t, db, fmt.Sprintf(`UPDATE ext_source_snapshot_evidence SET snapshot_json=json_insert(snapshot_json,'$.chunks[#]',json_object('id','%s','content_hash','%s')) WHERE version_node_id='version-target'`, chunk, hash))
		c.OperationID = "create-" + chunk
		c.Payload.TargetClause = &ClauseAnchor{ChunkID: chunk, ContentHash: hash}
		draft := runRelation(t, s, c)
		confirm := cmd("clause_confirm", "confirm-"+chunk)
		confirm.ID, confirm.ExpectedRevision = draft.ID, draft.Revision
		runRelation(t, s, confirm)
	}
	if v, partial := answerTargets(t, db, "source", wholeLibrary, "1"); len(v) != 4 || !partial {
		t.Fatal("routing budget", v, partial)
	}
	if v, partial := answerTargets(t, db, "source", `"docs":["source"]`, "1"); len(v) > 0 || partial {
		t.Fatal("scope must be applied before budget", v, partial)
	}
	updateRelationFixture(t, db, `INSERT INTO ext_repeal_notices(tenant_id,knowledge_base_id,notice_id,document_id,target_document_id,source_version_id,target_version_id,effective_at_ms,status,revision)
VALUES('7','kb','due','source','target','version-source','version-target',1,'scheduled',1)`)
	if v, partial := answerTargets(t, db, "source", wholeLibrary, "1"); len(v) > 0 || partial {
		t.Fatal("due repeal", v)
	}
}

func TestAnswerRoleNavigationHasTwoPinsAndDeclaration(t *testing.T) {
	for _, kind := range []string{"amends", "interprets", "cites", "explains_more", "reading_note", "related_to"} {
		t.Run(kind, func(t *testing.T) {
			s, db, _, _ := repealFixture(t)
			c := cmd("relation_declare", "declare-"+kind)
			c.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EdgeType: kind}
			result := runRelation(t, s, c)
			if kind == "related_to" {
				confirm := cmd("relation_confirm", "confirm")
				confirm.ID, confirm.ExpectedRevision = result.ID, result.Revision
				runRelation(t, s, confirm)
				if v, _ := answerTargets(t, db, "target", wholeLibrary, "1", "roles"); len(v) != 0 {
					t.Fatal("discovery link imported body", v)
				}
				return
			}
			for _, a := range []string{"source", "target"} {
				other, dir := "source", "incoming"
				if a == "source" {
					other, dir = "target", "outgoing"
				}
				v, more := answerTargets(t, db, a, wholeLibrary, "1", "roles")
				if more || len(v) != 1 || v[0]["kind"] != kind || v[0]["direction"] != dir || v[0]["relation_id"] != result.ID || v[0]["target"].(map[string]any)["version_id"] != "version-"+other || v[0]["effective_at_ms"] != nil {
					t.Fatal("missing or overstated role", v)
				}
				if v, more := answerTargets(t, db, a, fmt.Sprintf(`"docs":[%q]`, a), "1", "roles"); more || len(v) != 0 {
					t.Fatal("escaped file fence", v)
				}
			}
			updateRelationFixture(t, db, `UPDATE ext_document_relations SET status='revoked'`)
			if v, _ := answerTargets(t, db, "source", wholeLibrary, "1", "roles"); len(v) != 0 {
				t.Fatal("revoked", v)
			}
			updateRelationFixture(t, db, `UPDATE ext_document_relations SET status='active'; DELETE FROM ext_business_audit`)
			if v, _ := answerTargets(t, db, "source", wholeLibrary, "1", "roles"); len(v) != 0 {
				t.Fatal("missing audit", v)
			}
		})
	}
}

func TestAnswerRoleRepealMustBeApprovedAndNotYetDue(t *testing.T) {
	s, db, clock, create := repealFixture(t)
	*clock = time.Now().UTC()
	due := clock.Add(24 * time.Hour)
	create.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EffectiveAt: &due}
	created := runRelation(t, s, create)
	get := func() []map[string]any { v, _ := answerTargets(t, db, "target", wholeLibrary, "1", "roles"); return v }
	if v := get(); len(v) != 0 {
		t.Fatal("pending", v)
	}
	approve := cmd("repeal_approve", "approve")
	approve.ID, approve.ExpectedRevision = created.ID, created.Revision
	approved := runRelation(t, s, approve)
	if v := get(); len(v) != 1 || v[0]["kind"] != "repeals" || v[0]["direction"] != "incoming" || v[0]["effective_at_ms"] != float64(due.UnixMilli()) {
		t.Fatal("missing scheduled change", v)
	}
	if v, _ := answerTargets(t, db, "target", `"docs":["target"]`, "1", "roles"); len(v) > 0 {
		t.Fatal("file fence", v)
	}
	cancel := cmd("repeal_cancel", "cancel")
	cancel.ID, cancel.ExpectedRevision = approved.ID, approved.Revision
	runRelation(t, s, cancel)
	if v := get(); len(v) > 0 {
		t.Fatal("canceled", v)
	}
}

func mcpRoleRequest(t *testing.T, db *store.DB, anchor string) func(string) string {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var docs []map[string]any
		for _, id := range r.URL.Query()["ids"] {
			docs = append(docs, map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": "kb", "file_name": id + ".pdf"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": docs, "total": len(docs), "page": 1, "page_size": json.Number(r.URL.Query().Get("page_size"))})
	}))
	t.Cleanup(api.Close)
	client, err := weknora.NewClient(api.URL, "unit-fixture", 7)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := retrieval.NewPolicy(db, 7, []string{"kb"})
	if err != nil {
		t.Fatal(err)
	}
	server := &mcp.Server{DB: db, Client: client, Policy: policy.WithAttachments(client), Key: strings.Repeat("x", 32), Tenant: 7, KBs: []string{"kb"}}
	return func(scope string) string {
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"query_related_docs","arguments":{"document_id":"` + anchor + `","_native_scope":{"tenant_id":7,"knowledge_base_ids":["kb"],` + scope + `}}}}`
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+server.Key)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "structuredContent") {
			t.Fatal(w.Body.String())
		}
		return w.Body.String()
	}
}

func TestMCPAnswerRolesAreHintsNotEvidence(t *testing.T) {
	for _, kind := range []string{"amends", "interprets", "cites", "reading_note", "explains_more", "repeals", "related_to"} {
		t.Run(kind, func(t *testing.T) {
			s, db, clock, create := repealFixture(t)
			expected := "active"
			if kind == "repeals" {
				*clock = time.Now().UTC()
				due := clock.Add(time.Hour)
				create.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EffectiveAt: &due}
				draft := runRelation(t, s, create)
				approve := cmd("repeal_approve", "approve")
				approve.ID, approve.ExpectedRevision = draft.ID, draft.Revision
				runRelation(t, s, approve)
				expected = "scheduled"
			} else {
				c := cmd("relation_declare", "declare-"+kind)
				c.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EdgeType: kind}
				if kind == "related_to" {
					c.Payload.Similarity, c.Payload.Structure, c.Payload.Declaration = 0.8, 0.8, 0.8
				}
				draft := runRelation(t, s, c)
				if kind == "related_to" {
					confirm := cmd("relation_confirm", "confirm")
					confirm.ID, confirm.ExpectedRevision = draft.ID, draft.Revision
					runRelation(t, s, confirm)
					expected = "discovery_only"
				}
			}
			request := mcpRoleRequest(t, db, "target")
			read := func(grant string) []map[string]any {
				var body struct {
					Result struct {
						Content struct {
							Relations []map[string]any `json:"relations"`
							Notice    string           `json:"relation_notice"`
						} `json:"structuredContent"`
					} `json:"result"`
				}
				if err := json.Unmarshal([]byte(request(grant)), &body); err != nil {
					t.Fatal(err)
				}
				v := body.Result.Content
				if (len(v.Relations) > 0) != (v.Notice != "") {
					t.Fatal("lead disclaimer", v)
				}
				return v.Relations
			}
			if v := read(`"knowledge_ids":["target"]`); len(v) != 0 {
				t.Fatal("file fence", v)
			}
			const whole = `"whole_kb_ids":["kb"]`
			if v := read(whole); len(v) != 1 || v[0]["edge_type"] != kind || v[0]["review_status"] != expected || v[0]["direction"] != "incoming" || len(v[0]) != 6 {
				t.Fatal("unsafe lead", v)
			}
			if kind != "related_to" {
				updateRelationFixture(t, db, "DELETE FROM ext_business_audit")
				if v := read(whole); len(v) != 0 {
					t.Fatal("unaudited", v)
				}
			}
		})
	}
}

func TestAnswerRoleCrossLibraryGrantAndRevalidation(t *testing.T) {
	for _, kind := range []string{"amends", "interprets"} {
		t.Run(kind, func(t *testing.T) {
			s, db, _, _ := repealFixture(t)
			seedCrossKBTarget(t, db, "kb2", "target2", "version-target2")
			if _, e := lifecycle.NewStore(db).Append(t.Context(), lifecycle.Event{EventID: "active-target2", TenantID: 7, KnowledgeBaseID: "kb2", DocumentID: "target2", ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now()}); e != nil {
				t.Fatal(e)
			}
			updateRelationFixture(t, db, `INSERT INTO ext_document_version VALUES('version-target2','7','kb2','family-target2','target2',printf('%064d',1),1,'active-target2','','fixture','2026-11-02T00:00:00Z');
      INSERT INTO ext_source_snapshot_evidence VALUES('7','kb2','version-target2','{}',printf('%064d',2))`)
			c := cmd("relation_declare", "across-"+kind)
			c.Payload = Payload{DocumentID: "source", TargetDocumentID: "target2", TargetKnowledgeBaseID: "kb2", EdgeType: kind}
			runRelation(t, s, c)
			check := func(grant string, want bool) {
				t.Helper()
				rows, more := answerTargets(t, db, "source", grant, "1", "roles")
				if more || !want && len(rows) != 0 || want && (len(rows) != 1 || rows[0]["kind"] != kind || rows[0]["direction"] != "outgoing" || rows[0]["target"].(map[string]any)["knowledge_base_id"] != "kb2") {
					t.Fatalf("%v: %v", grant, rows)
				}
			}
			const selected = `"whole":true},{"kb":"kb2","docs":["target2"]`
			check(wholeLibrary, false)
			check(`"whole":true},{"kb":"kb2","docs":["other"]`, false)
			check(selected, true)
			updateRelationFixture(t, db, "UPDATE ext_document_relations SET cross_edge_id=NULL")
			check(selected, false)
		})
	}
}
