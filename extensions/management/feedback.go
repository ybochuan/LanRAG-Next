package management

import (
	"context"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

func (s *Server) feedbackTenantConfigured(tenant uint64) bool {
	for scope := range s.scopes {
		if scope.TenantID == tenant {
			return true
		}
	}
	return false
}

func (s *Server) executeQAFeedback(ctx context.Context, r Request, configured bool) (any, error) {
	body, err := decodeBusiness(r.Business)
	if err != nil {
		return nil, err
	}
	b := s.business
	if b == nil {
		b = business.New(s.db, s.sources, time.Now)
	}
	c := business.Command{Scope: provenance.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID},
		Action: r.Action, ActorID: r.ActorID, OperationID: r.OperationID, ID: body.ID, ExpectedRevision: r.ExpectedRevision, Payload: body.Payload}
	switch r.Action {
	case "qa_feedback_citation_choices":
		return b.CitationChoices(ctx, c)
	case "qa_feedback_submit":
		return b.SubmitQAFeedback(ctx, c, configured)
	case "qa_feedback_list":
		c.Page, c.PageSize, c.ListStatus, c.IncludeFeedbackContext = r.Page, r.PageSize, r.State, r.CanWrite
		return b.List(ctx, c)
	case "qa_feedback_review":
		return b.ReviewQAInbox(ctx, c)
	default:
		return nil, business.ErrInvalid
	}
}
