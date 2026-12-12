package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMultiKBNativeChildRequiresItsOwnVerifiedBody(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	child := &types.SearchResult{ID: "child", KnowledgeID: "doc", KnowledgeBaseID: "kb", ChunkType: "text", ParentChunkID: "parent", Content: "verified body", Metadata: map[string]string{"source_version_id": "stale"}}
	merged := *child
	merged.Content = "unverified parent + verified body"
	merged.ContentRewritten = true
	require.Nil(t, evidenceRow(&merged))
	merged.CitationSources = []*types.SearchResult{child}
	cm := &types.ChatManage{}
	cm.Query = "rule"
	cm.TenantID = 1
	cm.MergeResult = []*types.SearchResult{&merged}
	m := new(answerEvidence)
	err := m.filter(context.Background(), cm, func(_ context.Context, kb string, in []extensionbridge.SourceInput, q, question string) (extensionbridge.EvidenceSliceResult, error) {
		require.Equal(t, "kb", kb)
		require.Equal(t, "child", in[0].ChunkID)
		require.Equal(t, extensionbridge.SourceFieldHash(child.Content), in[0].ValueHash)
		return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"doc": "fixed"}}, nil
	})
	require.NoError(t, err)
	require.Len(t, cm.MergeResult, 1)
	got := cm.MergeResult[0]
	require.Equal(t, "verified body", got.Content)
	require.Equal(t, "fixed", got.Metadata["source_version_id"])
	require.Empty(t, got.ParentChunkID)
	require.Equal(t, "parent", child.ParentChunkID)
	require.Equal(t, "stale", child.Metadata["source_version_id"])
}
