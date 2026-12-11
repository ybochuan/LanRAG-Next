package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

type allScopeKnowledgeBases struct {
	*tagTargetKnowledgeBaseService
}

func (s allScopeKnowledgeBases) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return []*types.KnowledgeBase{s.kbs["doc-kb"], s.kbs["second-kb"]}, nil
}

func TestMultiKBDefaultSelectionKeepsNativeScope(t *testing.T) {
	for _, mode := range []string{types.AgentModeQuickAnswer, types.AgentModeSmartReasoning} {
		t.Run(mode, func(t *testing.T) {
			svc := newTagTargetSessionService()
			base := svc.knowledgeBaseService.(*tagTargetKnowledgeBaseService)
			base.kbs["doc-kb"].IndexingStrategy = types.DefaultIndexingStrategy()
			base.kbs["second-kb"] = &types.KnowledgeBase{ID: "second-kb", TenantID: 100, Type: types.KnowledgeBaseTypeDocument, IndexingStrategy: types.DefaultIndexingStrategy()}
			svc.knowledgeBaseService = allScopeKnowledgeBases{base}
			ctx := tagTargetContext()
			req := &types.QARequest{
				Session: &types.Session{ID: "session", TenantID: 100},
				CustomAgent: &types.CustomAgent{
					TenantID: 100,
					Config:   types.CustomAgentConfig{AgentMode: mode, KBSelectionMode: "all"},
				},
			}
			resolve := func(req *types.QARequest) types.SearchTargets {
				t.Helper()
				ids, docs, err := svc.resolveKnowledgeBases(ctx, req)
				require.NoError(t, err)
				targets, err := svc.buildSearchTargets(ctx, 100, ids, docs, req.TagScopes)
				require.NoError(t, err)
				return targets
			}
			all := resolve(req)
			require.ElementsMatch(t, []string{"doc-kb", "second-kb"}, all.GetAllKnowledgeBaseIDs())

			req.KnowledgeIDs = []string{"doc-1"}
			narrowed := resolve(req)
			require.Len(t, narrowed, 1)
			require.Equal(t, "doc-kb", narrowed[0].KnowledgeBaseID)
			require.Equal(t, []string{"doc-1"}, narrowed[0].KnowledgeIDs)

			req.KnowledgeIDs = nil
			req.TagScopes = []types.TagScope{{KnowledgeBaseID: "doc-kb", TagIDs: []string{"no-match"}}}
			require.Empty(t, resolve(req))
		})
	}
}
