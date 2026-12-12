package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestAgentFeedbackCitationUsesFinalCheckedToolInput(t *testing.T) {
	for _, mode := range []string{"ok", "truncated", "project-required", "wrong-body", "malformed-frame"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
			ctx, _ = extensionbridge.BeginSourceRunForTargets(ctx, "owner", "session", "attempt", types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "A"}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "B"}})
			ctx = WithKnowledgeEvidence(ctx, false, "Which form is required?", "")
			finish := "stop"
			if mode == "truncated" {
				finish = "length"
			}
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "answer", Done: true, FinishReason: finish}}}}}
			e := newTestEngine(t, model)
			e.toolRegistry = agenttools.NewToolRegistry()
			chunkID := "34d43871-d4f7-4c26-a612-d607eb23ad1f"
			if mode == "malformed-frame" {
				// A synthetic ID colliding with the XML tag name mangles the frame
				// during native source compaction. Never infer a proof from text alone.
				chunkID = "chunk"
			}
			ref := &types.SearchResult{ID: chunkID, KnowledgeID: "fixture-doc-123", KnowledgeBaseID: "B", Content: "original", ChunkType: "text", ChunkIndex: 5, Metadata: map[string]string{"source_version_id": "fixed"}}
			proof := types.FeedbackCitationAnchor{TenantID: 7, KnowledgeBaseID: "B", DocumentID: "fixture-doc-123", ChunkID: chunkID, VersionID: "fixed", ContentHash: types.FeedbackCitationContentHash("original")}
			rows := []map[string]any{{"result_index": 1, "chunk_id": chunkID, "knowledge_id": "fixture-doc-123", "knowledge_base_id": "B", "knowledge_title": "B", "content": "original", "chunk_type": "text"}}
			if mode == "wrong-body" {
				rows[0]["content"] = "changed"
			}
			raw, _ := json.Marshal(rows)
			checked := &agenttools.CheckedKnowledge{Status: "checked_no_match", Refs: []*types.SearchResult{ref}, FeedbackSources: []types.FeedbackCitationAnchor{proof}, Result: &types.ToolResult{Success: true, Output: string(raw), Data: map[string]any{"display_type": "search_results", "count": 1, "results": rows}}}
			if mode == "project-required" {
				checked.Status = "project_required"
			}
			search := &preparedGlobalSearch{evidenceSearchStub: evidenceSearchStub{BaseTool: agenttools.NewBaseTool(agenttools.ToolSearchKnowledge, "fixture", json.RawMessage(`{"type":"object"}`))}, result: checked}
			e.toolRegistry.RegisterTool(search)
			var complete event.AgentCompleteData
			e.eventBus.On(event.EventAgentComplete, func(_ context.Context, ev event.Event) error {
				complete = ev.Data.(event.AgentCompleteData)
				return nil
			})
			state := &types.AgentState{}
			req := ctx.Value(knowledgeEvidenceKey{}).(knowledgeEvidenceRequest)
			require.NoError(t, e.globalKnowledgeAnswer(ctx, state, req, "session", "msg", search))
			e.emitCompletionEvent(ctx, state, "session", "msg", time.Now())
			require.Equal(t, "msg", complete.MessageID)
			if mode == "ok" {
				require.Len(t, model.calls, 1)
				require.Contains(t, model.calls[0][3].Content, "<content>original</content>")
				require.Contains(t, model.calls[0][3].Content, `<chunk id="chunk://1"`)
				require.Equal(t, []types.FeedbackCitationAnchor{proof}, state.FeedbackCitationSources)
				require.Equal(t, []types.FeedbackCitationAnchor{proof}, complete.FeedbackCitationSources)
			} else {
				require.Empty(t, complete.FeedbackCitationSources)
			}
			if mode == "project-required" {
				require.Zero(t, model.callCount)
			}
		})
	}
}
