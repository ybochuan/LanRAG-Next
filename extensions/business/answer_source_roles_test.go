package business

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func assertSourceRole(t *testing.T, db *store.DB, doc, kind, status string) {
	t.Helper()
	check := func(rows []map[string]string, expected bool) {
		t.Helper()
		if !expected && len(rows) == 0 {
			return
		}
		if expected && len(rows) == 1 && len(rows[0]) == 2 && rows[0]["kind"] == kind && rows[0]["status"] == status {
			return
		}
		t.Fatalf("expected source role %v %s %s; received %+v", expected, kind, status, rows)
	}
	got := answerReceipt(t, db, doc, wholeLibrary, "1", "roles")
	if len(got.Targets) != 0 || got.Truncated {
		t.Fatal("unexpected current peer", got)
	}
	check(got.Roles, kind != "")
	check(answerReceipt(t, db, doc, wholeLibrary, "1").Roles, false)
	check(answerReceipt(t, db, doc, fmt.Sprintf(`"docs":[%q]`, doc), "1", "roles").Roles, false)
	req := mcpRoleRequest(t, db, doc)
	for _, g := range []string{`"whole_kb_ids":["kb"]`, fmt.Sprintf(`"knowledge_ids":[%q]`, doc)} {
		var body struct {
			Result struct {
				Content struct {
					Relations []map[string]any    `json:"relations"`
					Roles     []map[string]string `json:"source_roles"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if e := json.Unmarshal([]byte(req(g)), &body); e != nil {
			t.Fatal(e)
		}
		if len(body.Result.Content.Relations) > 0 {
			t.Fatal("MCP exposed historical peer")
		}
		check(body.Result.Content.Roles, kind != "" && g == `"whole_kb_ids":["kb"]`)
	}
}
func TestAnswerSourceRoleExecutedRepealIsNotAScheduledLink(t *testing.T) {
	for _, later := range []bool{false, true} {
		s, db, clock, create := repealFixture(t)
		due := clock.Add(-time.Hour)
		if later {
			due = clock.Add(time.Hour)
		}
		create.Payload = Payload{DocumentID: "source", TargetDocumentID: "target", EffectiveAt: &due}
		created := runRelation(t, s, create)
		approve := cmd("repeal_approve", "approved")
		approve.ID, approve.ExpectedRevision = created.ID, created.Revision
		runRelation(t, s, approve)
		if later {
			*clock = due
			if e := s.SweepRepeals(t.Context(), []provenance.Scope{create.Scope}); e != nil {
				t.Fatal(e)
			}
		}
		assertSourceRole(t, db, "source", "repeals", "applied")
		updateRelationFixture(t, db, `DELETE FROM ext_business_audit WHERE action='repeal_approve'`)
		assertSourceRole(t, db, "source", "", "")
	}
}
func TestAnswerSourceRoleFamilyCutoverHasNoHistoricalPeer(t *testing.T) {
	s, db, clock, create := familyReplacementFixture(t)
	d := runRelation(t, s, create)
	approve := cmd("family_replace_approve", "approved")
	approve.ID, approve.ExpectedRevision, approve.Payload.SecondConfirmation = d.ID, d.Revision, true
	runRelation(t, s, approve)
	*clock = *create.Payload.EffectiveAt
	if e := s.SweepFamilyReplacements(t.Context(), []provenance.Scope{create.Scope}); e != nil {
		t.Fatal(e)
	}
	assertSourceRole(t, db, "target", "supersedes", "applied")
	updateRelationFixture(t, db, "DELETE FROM ext_business_document_family_heads")
	assertSourceRole(t, db, "target", "", "")
}
func TestAnswerSourceRoleRevisionPublicationNeedsReceipt(t *testing.T) {
	s, db, _, _ := repealFixture(t)
	updateRelationFixture(t, db, "UPDATE ext_document_version SET source_format='docx' WHERE document_id='source'")
	c := cmd("revision_create_binary", "bin")
	c.Payload.DocumentID = "source"
	p := runRelation(t, s, c)
	approve := cmd("revision_approve", "approve")
	approve.ID, approve.ExpectedRevision = p.ID, p.Revision
	p = runRelation(t, s, approve)
	bind := cmd("revision_bind_binary", "bind")
	bind.ID, bind.ExpectedRevision, bind.Payload.TargetDocumentID = p.ID, p.Revision, "target"
	runRelation(t, s, bind)
	s.WithRemote(&remoteFixture{})
	if r, e := s.Publish(t.Context(), c.Scope, p.ID); e != nil || r.Status != "published" {
		t.Fatal(r, e)
	}
	assertSourceRole(t, db, "target", "supersedes", "published")
	updateRelationFixture(t, db, "DELETE FROM ext_business_audit WHERE action='revision_published'")
	assertSourceRole(t, db, "target", "", "")
}
func TestAnswerSourceRoleSplitIsOnlyThisReleasedPart(t *testing.T) {
	s, db, _, c, batch, parts := setupSplit(t)
	updateRelationFixture(t, db, fmt.Sprintf(`INSERT INTO ext_document_version VALUES('version-source','7','kb','family-source','source','%s',1,'active-source','','fixture','2026-11-02T00:00:00Z');
 INSERT INTO ext_source_snapshot_evidence VALUES('7','kb','version-source','{}','%s')`, textHash("old"), textHash("evidence")))
	approve := cmd("split_approve", "approve")
	approve.ID, approve.ExpectedRevision = batch.ID, batch.Revision
	s.WithRemote(&splitFixture{documents: map[string]RemoteDocument{}})
	runRelation(t, s, approve)
	for step, state := range []string{"publishing", "publishing", "published"} {
		if r, e := s.Publish(t.Context(), c.Scope, parts[0]); e != nil || r.Status != state {
			t.Fatal(r, e, state)
		}
		if step == 1 {
			seedSplitTarget(t, db, "target")
		}
	}
	assertSourceRole(t, db, "target", "split_from", "published")
	updateRelationFixture(t, db, "DELETE FROM ext_business_audit WHERE action='revision_published'")
	assertSourceRole(t, db, "target", "", "")
}
func TestAnswerSourceRoleProjectionAndNoFabricatedMerge(t *testing.T) {
	_, db, _, c := repealFixture(t)
	updateRelationFixture(t, db, `INSERT INTO ext_lineage_edge VALUES('mere-edge','7','kb','version-source','version-target','merged_into','governance_critical','2026-11-02T00:00:00Z')`)
	assertSourceRole(t, db, "target", "", "")
	assertSourceRole(t, db, "source", "", "")
	registry := lineage.NewRegistry(db, nil)
	if err := registry.RecordDerived(t.Context(), c.Scope, "version-source", "version-target"); err != nil {
		t.Fatal(err)
	}
	assertSourceRole(t, db, "source", "derived_from", "projection_only")
	assertSourceRole(t, db, "target", "derived_from", "projection_source")
	updateRelationFixture(t, db, `INSERT INTO ext_document_availability VALUES(7,'kb','source','missing','','fixture')`)
	assertSourceRole(t, db, "target", "", "")
}
