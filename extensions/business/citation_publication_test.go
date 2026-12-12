package business

import (
	"database/sql"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
)

func TestSingleCitationPublicationLifecycle(t *testing.T) {
	for _, ending := range []string{"withdraw", "new-version"} {
		t.Run(ending, func(t *testing.T) {
			s, db, seed := clauseFixture(t, "exception_to")
			ctx := t.Context()
			now := s.now()
			s.now = func() time.Time { return now }
			pin := FeedbackCitation{ClauseAnchor: *seed.Payload.SourceClause, DocumentID: "source", VersionID: "version-source"}
			snapshot := func() string {
				var body string
				if err := db.View(ctx, func(tx *sql.Tx) error {
					return tx.QueryRow("SELECT snapshot_json FROM ext_source_snapshot_evidence WHERE version_node_id='version-source'").Scan(&body)
				}); err != nil {
					t.Fatal(err)
				}
				return body
			}
			before := snapshot()
			submit := cmd("qa_feedback_submit", "submit-one")
			submit.ActorID = "7:owner"
			submit.Payload = Payload{SessionID: "session", MessageID: "message", FeedbackContext: &FeedbackContext{Rating: "correction"}, SelectedCitation: &pin, Text: "Please review only this deadline"}
			pending, err := s.SubmitQAFeedback(ctx, submit, true)
			if err != nil || pending.Status != "pending_review" {
				t.Fatal(pending, err)
			}
			reader := corrections.New(db, s.now)
			check := func(question string, want int) {
				t.Helper()
				rows, e := reader.SourcesForQuestion(ctx, correctionScope(submit.Scope), []string{"source"}, "5 个工作日", question)
				if e != nil || len(rows) != want {
					t.Fatal(question, len(rows), want, e)
				}
				if want > 0 && (rows[0].ChunkID != pin.ChunkID || rows[0].DocumentID != pin.DocumentID || rows[0].ContentHash != pin.ContentHash) {
					t.Fatal("wrong citation")
				}
			}
			const q = "松桥项目报销期限"
			check(q, 0)
			approve := cmd("feedback_approve", "review")
			approve.ID, approve.ExpectedRevision = pending.ID, pending.Revision
			approve.Payload = Payload{Text: "Corrected deadline: 5 个工作日", AppliesWhen: "Reimbursement deadline", AppliesProject: "松桥项目", SourceClause: &pin.ClauseAnchor}
			reviewed, err := s.Execute(ctx, approve)
			if err != nil || reviewed.Status != "approved" {
				t.Fatal(reviewed, err)
			}
			check(q, 0)
			act := cmd("feedback_activate", "activate")
			act.ID, act.ExpectedRevision = reviewed.ID, reviewed.Revision
			now = now.Add(49 * time.Hour)
			active, err := s.Execute(ctx, act)
			if err != nil || active.Status != "active" {
				t.Fatal(active, err)
			}
			check(q, 1)
			check("南桥项目报销期限", 0)
			check("报销期限", 0)
			if ending == "withdraw" {
				c := cmd("feedback_withdraw", "withdraw")
				c.ID, c.ExpectedRevision = active.ID, active.Revision
				if _, e := s.Execute(ctx, c); e != nil {
					t.Fatal(e)
				}
			} else {
				if e := db.Write(ctx, func(tx *sql.Tx) error {
					_, e := tx.Exec("INSERT INTO ext_lineage_node VALUES('version-source-next','7','kb','document_version','source','2026-11-02T00:01:00Z'); UPDATE ext_document_version_family SET current_version_node_id='version-source-next' WHERE document_id='source'")
					return e
				}); e != nil {
					t.Fatal(e)
				}
			}
			check(q, 0)
			if before != snapshot() {
				t.Fatal("source snapshot mutated")
			}
		})
	}
}
