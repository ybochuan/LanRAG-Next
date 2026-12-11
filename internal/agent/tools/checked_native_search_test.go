package tools

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCheckedSearchUsesNativeToolAndPreservesExplicitFileScope(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	a := checkedRow("A", "a", "a-1", "Current expense policy: a receipt is required.")
	b := checkedRow("B", "b", "b-1", "The filing form is Annex 1.")
	hidden := checkedRow("B", "other", "b-2", "PRIVATE_OTHER_FILE")
	c := checkedRow("C", "c", "c-1", "PRIVATE_OTHER_LIBRARY")
	a.Score = .9
	b.Score = .8
	hidden.Score = 1
	c.Score = .99
	svc := &stubKnowledgeBaseService{results: []*types.SearchResult{hidden.SearchResult, c.SearchResult, b.SearchResult, a.SearchResult}}
	search := NewSearchKnowledgeTool(svc, nil, nil, types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "B", KnowledgeIDs: []string{"b"}, TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "unused", TenantID: 7}}, nil, &config.Config{Conversation: &config.ConversationConfig{}})
	registry := NewToolRegistry()
	registry.RegisterTool(search)
	for _, rejectB := range []bool{false, true} {
		var calls []string
		res, err := registry.searchCheckedKnowledge(t.Context(), "expense policy and form", "expense policy and form", func(_ context.Context, kb string, in []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
			calls = append(calls, kb)
			v := extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{}}
			for _, f := range in {
				require.NotContains(t, []string{"c", "other"}, f.DocumentID)
				v.Versions[f.DocumentID] = "current-" + kb
			}
			if rejectB && kb == "B" {
				return v, errors.New("revision changed")
			}
			return v, nil
		})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"A", "B"}, calls)
		raw, _ := json.Marshal(res)
		require.NotContains(t, string(raw), "PRIVATE_OTHER_")
		require.NotContains(t, string(raw), "OLD_DESCRIPTOR_MARKER")
		require.Contains(t, res.Result.Output, "receipt is required")
		if rejectB {
			require.Len(t, res.Refs, 1)
			require.NotContains(t, string(raw), "filing form")
			require.Equal(t, "partial_sources", res.Status)
		} else {
			require.Len(t, res.Refs, 2)
			require.Equal(t, "A", res.Refs[0].KnowledgeBaseID)
			require.Contains(t, res.Result.Output, "filing form")
			require.Equal(t, "checked_no_match", res.Status)
		}
	}
	registry.SetExecutionGuard(func(context.Context, types.Tool) error { return errors.New("execution denied") })
	res, err := registry.searchCheckedKnowledge(t.Context(), "query", "query", func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
		t.Fatal("a denied tool must not reach source check")
		return extensionbridge.EvidenceSliceResult{}, nil
	})
	require.Error(t, err)
	require.Nil(t, res)
}
