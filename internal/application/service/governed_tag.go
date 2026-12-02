package service

import (
	"context"

	werrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
)

func (s *knowledgeService) preflightNewKnowledgeTags(ctx context.Context, kb *types.KnowledgeBase, ids []string) error {
	if len(ids) == 0 || !types.ProtectNativeTags(kb.TenantID, kb.ID) {
		return nil
	}
	return s.validateKnowledgeTagIDs(ctx, kb.TenantID, kb.ID, ids, true)
}

// EnsureGovernedTag is the native catalog operation for the authenticated Host.
func (s *knowledgeTagService) EnsureGovernedTag(ctx context.Context, kbID, name string) (types.KnowledgeTag, error) {
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, kbID)
	if err != nil {
		return types.KnowledgeTag{}, err
	}
	ctx, err = requireKBWrite(ctx, kb)
	if err != nil {
		return types.KnowledgeTag{}, err
	}
	repo, ok := s.repo.(interface {
		EnsureGovernedTag(context.Context, uint64, string, string) (types.KnowledgeTag, error)
	})
	if !ok {
		return types.KnowledgeTag{}, werrors.NewServiceUnavailableError("native tag governance unavailable")
	}
	return repo.EnsureGovernedTag(ctx, kb.TenantID, kb.ID, name)
}

// ApplyGovernedKnowledgeTags reuses native document write authorization.
func (s *knowledgeService) ApplyGovernedKnowledgeTags(ctx context.Context, kbID, documentID string, update types.GovernedTagUpdate) ([]string, error) {
	doc, kb, err := loadKnowledgeWrite(ctx, s.repo, s.kbService, documentID)
	if err != nil {
		return nil, err
	}
	if kb.ID != kbID || kb.Type != types.KnowledgeBaseTypeDocument {
		return nil, werrors.NewForbiddenError("native tag governance outside knowledge base scope")
	}
	repo, ok := s.repo.(interface {
		ApplyGovernedKnowledgeTags(context.Context, uint64, string, string, types.GovernedTagUpdate) ([]string, error)
	})
	if !ok {
		return nil, werrors.NewServiceUnavailableError("native tag governance unavailable")
	}
	return repo.ApplyGovernedKnowledgeTags(ctx, doc.TenantID, doc.KnowledgeBaseID, doc.ID, update)
}
