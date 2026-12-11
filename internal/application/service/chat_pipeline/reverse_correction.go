package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"slices"
)

func (p *PluginSearchParallel) recoverApprovedSources(ctx context.Context, cm *types.ChatManage, hits, allowed, excluded []string) extensionbridge.CorrectionEvidence {
	if p.chunkRepo == nil || p.knowledgeRepo == nil {
		return extensionbridge.CorrectionEvidence{Status: "unavailable"}
	}
	reader := extensionbridge.CorrectionNativeReader{GetChunk: p.chunkRepo.GetChunkByID, GetDocument: p.knowledgeRepo.GetKnowledgeByID,
		PermitDocuments: func(ctx context.Context, t uint64, k string, docs []string) (map[string]bool, error) {
			var current []string
			for _, d := range docs {
				if slices.Contains(allowed, d) && !slices.Contains(excluded, d) {
					current = append(current, d)
				}
			}
			if len(current) == 0 {
				return nil, nil
			}
			return governedDocuments(ctx, t, []string{k}, current)
		}}
	return extensionbridge.LoadCorrectionEvidence(ctx, cm.SearchTargets, hits, correctionQuery(cm), cm.Query, reader)
}
