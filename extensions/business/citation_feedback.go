package business

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"strings"
	"time"
)

// A receipt may be replayed after its notification has already been read.
// Only the transaction that actually created a scoped record signals the bell.
func (r Result) NotifyPending() bool {
	return r.Status == "pending_review" && (!r.CitationScoped || r.newCitation)
}

type CitationChoice struct {
	FeedbackCitation
	Submitted bool `json:"submitted,omitempty"`
}

func citationIdentity(c Command, p FeedbackCitation) string {
	return digest(struct {
		Scope                   provenance.Scope
		Actor, Session, Message string
		Pin                     FeedbackCitation
	}{c.Scope, c.ActorID, c.Payload.SessionID, c.Payload.MessageID, p})[:32]
}
func validSelectedPin(p *FeedbackCitation) bool {
	return p != nil && p.ClauseAnchor.valid() && validID(p.DocumentID) && validID(p.VersionID) && p.ChunkIndex >= 0
}

func (s *Service) CitationChoices(ctx context.Context, c Command) ([]CitationChoice, error) {
	_, owner := feedbackOwner(c)
	if !owner || c.Action != "qa_feedback_citation_choices" || !validID(c.Scope.KnowledgeBaseID) || !validID(c.Payload.SessionID) || !validID(c.Payload.MessageID) || len(c.Payload.CitationPins) == 0 || len(c.Payload.CitationPins) > maxFeedbackCitations {
		return nil, ErrInvalid
	}
	out := []CitationChoice{}
	err := s.db.View(ctx, func(tx *sql.Tx) error {
		for _, p := range c.Payload.CitationPins {
			if !validSelectedPin(&p) {
				return ErrInvalid
			}
			if e := s.currentQAPin(ctx, tx, c.Scope, &p); e != nil {
				if errors.Is(e, ErrConflict) || errors.Is(e, sql.ErrNoRows) {
					continue
				}
				return e
			}
			var submitted bool
			if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ext_qa_feedback WHERE tenant_id=? AND knowledge_base_id=? AND feedback_id=?)", args(c.Scope, citationIdentity(c, p))...).Scan(&submitted); e != nil {
				return e
			}
			out = append(out, CitationChoice{p, submitted})
		}
		return nil
	})
	return out, err
}

func (s *Service) submitSelectedCitation(ctx context.Context, c Command, configured bool) (Result, error) {
	_, owner := feedbackOwner(c)
	p := c.Payload
	pin := p.SelectedCitation
	if !configured {
		return Result{}, ErrConflict
	}
	if !owner || !validID(c.Scope.KnowledgeBaseID) || !validID(p.SessionID) || !validID(p.MessageID) || c.Action != "qa_feedback_submit" || c.ID != "" || c.ExpectedRevision != 0 || !validSelectedPin(pin) || p.FeedbackContext == nil || *p.FeedbackContext != (FeedbackContext{Rating: "correction"}) || !validFeedbackText(p.Text, 16000) || strings.TrimSpace(p.Text) == "" || len(p.CitedChunkIDs) > 0 || p.Reason != "" {
		return Result{}, ErrInvalid
	}
	dest := c.Scope
	id := citationIdentity(c, *pin)
	// Tenant namespace deliberately shared by all feedback op IDs. Retain the
	// destination in the receipt digest so the same key cannot be redirected.
	c.Scope.KnowledgeBaseID = ""
	c.Payload = Payload{TargetKnowledgeBaseID: dest.KnowledgeBaseID, SessionID: p.SessionID, MessageID: p.MessageID, Text: p.Text, FeedbackContext: &FeedbackContext{Rating: "correction", CitationScoped: true}, SelectedCitation: pin}
	created := false
	out, e := s.transact(ctx, c, func(tx *sql.Tx) (Result, error) {
		if e := s.currentQAPin(ctx, tx, dest, pin); e != nil {
			return Result{}, e
		}
		chunks, _ := json.Marshal([]FeedbackCitation{*pin})
		result, e := tx.ExecContext(ctx, `INSERT INTO ext_qa_feedback(tenant_id,knowledge_base_id,feedback_id,submitted_at,rating,reason,text,submitted_context,citation_chunks,status,revision)
 VALUES(?,?,?,?,'correction','',?,'{"rating":"correction","citation_scoped":true}',?,'pending_review',1)
 ON CONFLICT(tenant_id,knowledge_base_id,feedback_id) DO NOTHING`, args(dest, id, s.now().UTC().Format(time.RFC3339Nano), strings.TrimSpace(p.Text), string(chunks))...)
		if e != nil {
			return Result{}, e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return Result{}, e
		}
		if n != 1 {
			return Result{}, ErrConflict
		}
		created = true
		return Result{ID: id, Status: "pending_review", Revision: 1, CitationScoped: true}, nil
	})
	out.newCitation = created && e == nil
	return out, e
}
