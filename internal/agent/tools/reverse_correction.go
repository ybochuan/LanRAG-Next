package tools

import (
	"context"
	"slices"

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

// Recovery can rediscover a native hit. Keep its rank and reserve only one
// slot per exact original. Leave reverse.Rows and its aligned checks intact:
// FinalChecker still has to confirm the pinned version and correction.
func mergeRecoveredSources(ranked []*searchResultWithMeta, originals []*types.SearchResult, query string, limit int) []*searchResultWithMeta {
	if len(originals) == 0 {
		return ranked
	}
	// Native hits need not carry a version yet; never bind one to two versions.
	pinned := make(map[*searchResultWithMeta]string, len(originals))
	for _, source := range originals {
		if len(pinned) == limit {
			break
		}
		version := source.Metadata["source_version_id"]
		i := slices.IndexFunc(ranked, func(row *searchResultWithMeta) bool {
			r := row.SearchResult
			return row.KnowledgeBaseID == source.KnowledgeBaseID && r.KnowledgeBaseID == source.KnowledgeBaseID &&
				r.KnowledgeID == source.KnowledgeID && r.ID == source.ID && r.ChunkIndex == source.ChunkIndex &&
				r.ChunkType == source.ChunkType && r.ContentRevision == source.ContentRevision && r.Content == source.Content &&
				r.KnowledgeTitle == source.KnowledgeTitle && r.KnowledgeFilename == source.KnowledgeFilename &&
				(r.Metadata["source_version_id"] == "" || r.Metadata["source_version_id"] == version) &&
				(pinned[row] == "" || pinned[row] == version)
		})
		if i < 0 {
			i = len(ranked)
			ranked = append(ranked, &searchResultWithMeta{
				SearchResult: source, SourceQuery: query, QueryType: "correction",
				KnowledgeBaseID: source.KnowledgeBaseID, KnowledgeBaseType: types.KnowledgeBaseTypeDocument,
			})
		}
		pinned[ranked[i]] = version
	}
	if len(ranked) <= limit {
		return ranked
	}
	free := limit - len(pinned)
	kept := ranked[:0]
	for _, row := range ranked {
		if _, reserved := pinned[row]; !reserved {
			if free == 0 {
				continue
			}
			free--
		}
		kept = append(kept, row)
	}
	return kept
}
