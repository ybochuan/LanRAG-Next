package tools

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
)

func (t *SearchKnowledgeTool) recoverCheckedSources(ctx context.Context, targets types.SearchTargets, kbs []*types.KnowledgeBase, hits []string, q, question string) extensionbridge.CorrectionEvidence {
	if t.chunkService == nil || t.knowledgeService == nil {
		return extensionbridge.CorrectionEvidence{Status: "unavailable", Partial: true}
	}
	var allowed types.SearchTargets
	for _, target := range targets {
		if target == nil {
			continue
		}
		for _, kb := range kbs {
			if kb != nil && kb.ID == target.KnowledgeBaseID && kb.Type == types.KnowledgeBaseTypeDocument && (target.TenantID == 0 || kb.TenantID == target.TenantID) {
				allowed = append(allowed, target)
				break
			}
		}
	}
	reader := extensionbridge.CorrectionNativeReader{PermitDocuments: governedDocuments, GetDocument: func(ctx context.Context, tenant uint64, d string) (*types.Knowledge, error) {
		return authorizeKnowledgeInSearchTargets(ctx, allowed, d, t.knowledgeService)
	}, GetChunk: func(ctx context.Context, tenant uint64, c string) (*types.Chunk, error) {
		return authorizeChunkInSearchTargets(ctx, allowed, c, t.chunkService, t.knowledgeService)
	}}
	return extensionbridge.LoadCorrectionEvidence(ctx, allowed, hits, q, question, reader)
}
