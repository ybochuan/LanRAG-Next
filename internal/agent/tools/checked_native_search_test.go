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

func TestCheckedSearchKeepsNativeScopeOnLaterSearch(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	targets := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledge, KnowledgeIDs: []string{"b"}, KnowledgeBaseID: "B", TenantID: 7}}
	var results []*types.SearchResult
	for i, item := range [][2]string{{"A", "governance-revoked"}, {"B", "private"}, {"A", "active"}, {"B", "b"}} {
		r := checkedRow(item[0], item[1], "chunk-"+item[1], "BODY-"+item[1]).SearchResult
		r.Score = 1 - float64(i)*.1
		results = append(results, r)
	}
	r := NewToolRegistry()
	r.RegisterTool(NewSearchKnowledgeTool(&stubKnowledgeBaseService{results: results}, nil, nil, targets, nil, &config.Config{Conversation: &config.ConversationConfig{}}))
	check := func(_ context.Context, kb string, inputs []extensionbridge.SourceInput, q, question string) (extensionbridge.EvidenceSliceResult, error) {
		require.Equal(t, "narrow", q)
		require.Equal(t, "original", question)
		for _, in := range inputs {
			require.NotContains(t, []string{"private", "governance-revoked"}, in.DocumentID)
		}
		if kb == "B" {
			return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"b": "v1"}}, nil
		}
		return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", CurrentEvidence: true, CurrentDocumentIDs: []string{"active"}}, nil
	}
	got, err := r.executeChecked(t.Context(), json.RawMessage(`{"query":"narrow","mode":"keyword","limit":1,"knowledge_base_ids":["A"]}`), "original", check, false)
	require.NoError(t, err)
	require.Len(t, got.Refs, 1)
	require.Equal(t, "BODY-active", got.Refs[0].Content)
	require.Equal(t, "native_current", got.Refs[0].Metadata["source_evidence_kind"])
	_, err = r.executeChecked(t.Context(), json.RawMessage(`{"query":"narrow","knowledge_base_ids":["outside"]}`), "original", check, false)
	require.Error(t, err)

	old := governedDocuments
	t.Cleanup(func() { governedDocuments = old })
	governedDocuments = func(ctx context.Context, tenant uint64, kb string, ids []string) (map[string]bool, error) {
		if kb == "B" {
			return nil, errors.New("unavailable library")
		}
		return old(ctx, tenant, kb, ids)
	}
	got, err = r.searchCheckedKnowledge(t.Context(), "narrow", "original", check)
	require.NoError(t, err)
	require.Len(t, got.Refs, 1)
	require.Equal(t, "BODY-active", got.Refs[0].Content)
	require.Equal(t, "partial_sources", got.Status)
	require.NotContains(t, got.Result.Output, "governance-revoked")
}
