package chatpipeline

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestAnswerStageProgressPairsAndCopiesNoPrivatePayload(t *testing.T) {
	bus := &recordingEventBus{}
	cm := &types.ChatManage{
		PipelineRequest: types.PipelineRequest{SessionID: "new-progress-session", Query: "not emitted"},
		PipelineContext: types.PipelineContext{EventBus: bus},
	}
	ctx := context.Background()
	for _, phase := range []string{RerankProgressTool, VerifySourcesProgressTool} {
		end := BeginAnswerStageProgress(ctx, cm, phase)
		end("failed")
		end("done")
	}
	require.Len(t, bus.events, 4)
	for i, phase := range []string{RerankProgressTool, VerifySourcesProgressTool} {
		call := bus.events[2*i].Data.(event.AgentToolCallData)
		result := bus.events[2*i+1].Data.(event.AgentToolResultData)
		require.Equal(t, phase, call.ToolName)
		require.Equal(t, call.ToolCallID, result.ToolCallID)
		require.False(t, result.Success)
		require.Empty(t, call.Arguments)
		require.Empty(t, result.Output)
		require.Empty(t, result.Error)
		require.Equal(t, map[string]interface{}{"outcome": "failed"}, result.Data)
	}
	BeginAnswerStageProgress(ctx, cm, "untrusted phase")("done")
	BeginAnswerStageProgress(ctx, nil, RerankProgressTool)("done")
	require.Len(t, bus.events, 4)
}
