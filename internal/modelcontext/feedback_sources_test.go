package modelcontext

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestConsumedFeedbackSourcesExactProviderBodyAndFinalCitation(t *testing.T) {
	const text = "Atlas <limit> & amount"
	r := NewRegistry(true)
	result := &types.ToolResult{Success: true, Data: map[string]any{
		"display_type": "search_results", "results": []map[string]any{
			{"chunk_id": "cB", "knowledge_id": "dB", "knowledge_base_id": "kB", "knowledge_title": "B", "chunk_index": 3, "content": text, "chunk_type": "text"},
		},
	}}
	rendered := r.ModelToolResultForTool("search_knowledge", result)
	require.Contains(t, rendered, "<content>")
	b := types.FeedbackCitationAnchor{TenantID: 7, KnowledgeBaseID: "kB", DocumentID: "dB", ChunkID: "cB", VersionID: "vB", ContentHash: types.FeedbackCitationContentHash(text)}
	a := b
	a.DocumentID, a.ChunkID, a.KnowledgeBaseID = "dA", "cA", "kA"
	r.RegisterChunk(ChunkReference{ChunkID: "cA", KnowledgeID: "dA", KnowledgeBaseID: "kA"})
	proof := []types.FeedbackCitationAnchor{a, b}
	for _, tc := range []struct {
		name, role, body string
		tool, ok         bool
	}{
		{"ordinary", "user", rendered, false, true},
		{"agent", "tool", rendered, true, true},
		{"assistant-history", "assistant", rendered, false, false},
		{"question-not-tool", "user", rendered, true, false},
		{"attachment-card", "tool", "download B /attachment/cB", true, false},
		{"truncated", "tool", strings.Split(rendered, "</content>")[0], true, false},
		{"rewritten", "user", strings.ReplaceAll(rendered, "Atlas", "Beryl"), false, false},
		{"ambiguous", "tool", rendered + strings.ReplaceAll(rendered, "Atlas", "Beryl"), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := r.ConsumedFeedbackSources(proof, []chat.Message{{Role: tc.role, Content: tc.body}}, tc.tool)
			if !tc.ok {
				require.Empty(t, got)
				return
			}
			require.Equal(t, []types.FeedbackCitationAnchor{b}, got)
			m := &types.Message{ID: "m", SessionID: "s", Role: "assistant", IsCompleted: true,
				Content: `<kb doc="A" chunk_id="cA" kb_id="kA" /> <kb doc="B" chunk_id="cB" kb_id="kB" />`,
				KnowledgeReferences: types.References{
					&types.SearchResult{ID: "cA", KnowledgeID: "dA", KnowledgeBaseID: "kA", Content: text, ChunkType: "text", Metadata: map[string]string{"source_version_id": "vB"}},
					&types.SearchResult{ID: "cB", KnowledgeID: "dB", KnowledgeBaseID: "kB", Content: text, ChunkType: "text", ChunkIndex: 3, Metadata: map[string]string{"source_version_id": "vB"}},
				}}
			m.SealFeedbackCitations(7, got)
			pins := m.CurrentFeedbackCitations(7)
			require.Len(t, pins, 1)
			require.Equal(t, 2, pins[0].ReferenceIndex)
			require.Equal(t, "cB", pins[0].ChunkID)
		})
	}
}
