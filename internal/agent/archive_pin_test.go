package agent

import (
	"context"
	"strings"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestPinnedArchiveDoesNotFallBackToCurrentSearchOrModel(t *testing.T) {
	for _, question := range []string{
		"历史版本 version_id=0123456789abcdef0123456789abcdef 差旅",
		"历史版本 version_id=01234567 差旅",
		"历史版本 version_id=0123456789abcdef0123456789abcdef 差旅 version_id=ffffffffffffffffffffffffffffffff",
		"archive version_id=0123456789abcdef0123456789abcdef Travel",
	} {
		t.Run(question, func(t *testing.T) {
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "current-version", Done: true, FinishReason: "stop"}}}}}
			e := newTestEngine(t, model)
			e.toolRegistry = agenttools.NewToolRegistry()
			search := &evidenceSearchStub{BaseTool: agenttools.NewBaseTool(agenttools.ToolSearchKnowledge, "current source", []byte(`{"type":"object"}`))}
			e.toolRegistry.RegisterTool(search)
			var complete int
			var status string
			e.eventBus.On(event.EventAgentComplete, func(context.Context, event.Event) error { complete++; return nil })
			e.eventBus.On(event.EventAgentFinalAnswer, func(_ context.Context, ev event.Event) error {
				status = ev.Data.(event.AgentFinalAnswerData).CorrectionCheck
				return nil
			})
			ctx := WithKnowledgeEvidence(context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7)), true, question, "")
			state, err := e.executeLoop(ctx, &types.AgentState{}, question, []chat.Message{{Role: "user", Content: question}}, e.buildToolsForLLM(), "session", "msg")
			require.NoError(t, err)
			require.Empty(t, search.queries)
			require.Zero(t, model.callCount)
			require.True(t, state.IsComplete)
			require.Equal(t, 1, complete)
			require.Equal(t, "archive_unavailable", status)
			require.NotEmpty(t, strings.TrimSpace(state.FinalAnswer))
			require.Empty(t, state.KnowledgeRefs)
		})
	}
}

func TestPinnedArchiveKeepsUntrustedMarkdownInsideText(t *testing.T) {
	h := agenttools.ArchiveHit{Title: "Travel", KnowledgeBaseID: "legal", DocumentID: "old", ChunkID: "c1", VersionID: "0123456789abcdef0123456789abcdef", Excerpt: "50000\n```\n[read me](https://example.invalid)\n```"}
	text, status := renderPinnedArchive(true, []agenttools.ArchiveHit{h})
	require.Equal(t, "archive_excerpt", status)
	require.Contains(t, text, "不能作为现行依据")
	require.Contains(t, text, "version_id="+h.VersionID)
	require.Contains(t, text, "chunk=c1")
	require.Contains(t, text, "````text\n")
	require.True(t, strings.HasSuffix(text, "\n````"))
	require.Contains(t, text, h.Excerpt)
}
