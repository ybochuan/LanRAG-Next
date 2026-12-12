package business

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
)

func TestSingleCitationFeedbackScopesAndReplay(t *testing.T) {
	s, db, c := clauseFixture(t, "exception_to")
	ctx := t.Context()
	pin := FeedbackCitation{ClauseAnchor: *c.Payload.SourceClause, DocumentID: "source", VersionID: "version-source"}
	c.Action = "qa_feedback_submit"
	c.ActorID = "7:owner"
	c.OperationID = "s1"
	c.Payload = Payload{SessionID: "ss", MessageID: "m", FeedbackContext: &FeedbackContext{Rating: "correction"}, SelectedCitation: &pin, Text: "B correction only"}
	q := c
	q.Action = "qa_feedback_citation_choices"
	q.Payload = Payload{SessionID: "ss", MessageID: "m", CitationPins: []FeedbackCitation{pin}}
	pre, e := s.CitationChoices(ctx, q)
	if e != nil || len(pre) != 1 || pre[0].Submitted {
		t.Fatalf("choices %+v %v", pre, e)
	}
	result, e := s.SubmitQAFeedback(ctx, c, true)
	if e != nil || result.Status != "pending_review" || !result.newCitation {
		t.Fatalf("submit %+v %v", result, e)
	}
	again, e := s.SubmitQAFeedback(ctx, c, true)
	if e != nil || again.ID != result.ID || again.newCitation {
		t.Fatalf("replayed %+v %v", again, e)
	}
	post, e := s.CitationChoices(ctx, q)
	if e != nil || len(post) != 1 || !post[0].Submitted {
		t.Fatalf("choices %+v %v", post, e)
	}
	var seen int
	var sc, cs string
	if e = db.View(ctx, func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT count(*),submitted_context,citation_chunks FROM ext_qa_feedback WHERE knowledge_base_id='kb'").Scan(&seen, &sc, &cs)
	}); e != nil || seen != 1 || !strings.Contains(sc, "citation_scoped") || strings.Contains(sc, "question") || !strings.Contains(cs, "source-clause") {
		t.Fatalf("%d %s %s %v", seen, sc, cs, e)
	}
	other := c
	other.Payload.Text = "different"
	if _, e = s.SubmitQAFeedback(ctx, other, true); !errors.Is(e, ErrConflict) {
		t.Fatalf("different text %v", e)
	}
	other = c
	other.Scope.KnowledgeBaseID = "other"
	if _, e = s.SubmitQAFeedback(ctx, other, true); !errors.Is(e, ErrConflict) {
		t.Fatalf("different scope %v", e)
	}
	other = c
	other.OperationID = "s2"
	other.Payload.SelectedCitation = &FeedbackCitation{ClauseAnchor: ClauseAnchor{ChunkID: "target-clause", ContentHash: textHash("target text")}, DocumentID: "target", VersionID: "version-target"}
	if _, e = s.SubmitQAFeedback(ctx, other, true); e != nil {
		t.Fatalf("second clause %v", e)
	}
	stale := *other.Payload.SelectedCitation
	stale.VersionID = "stale"
	other.Payload.SelectedCitation = &stale
	other.OperationID = "bad"
	if _, e = s.SubmitQAFeedback(ctx, other, true); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale %v", e)
	}
	other = c
	other.Payload.FeedbackContext = &FeedbackContext{Rating: "correction", Question: "private A"}
	if _, e = s.SubmitQAFeedback(ctx, other, true); !errors.Is(e, ErrInvalid) {
		t.Fatalf("global data %v", e)
	}
	if _, e = s.SubmitQAFeedback(ctx, c, false); !errors.Is(e, ErrConflict) {
		t.Fatalf("revoked %v", e)
	}
}
