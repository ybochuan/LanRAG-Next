package chatpipeline

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

const (
	RerankProgressTool        = "rerank_candidates"
	VerifySourcesProgressTool = "verify_answer_sources"
)

// BeginAnswerStageProgress is display-only. Its vocabulary is deliberately
// closed; it never forwards query text, source IDs or provider errors.
func BeginAnswerStageProgress(ctx context.Context, cm *types.ChatManage, tool string) func(string) {
	if cm == nil || cm.EventBus == nil || ctx.Err() != nil || (tool != RerankProgressTool && tool != VerifySourcesProgressTool) {
		return func(string) {}
	}
	id, started := uuid.NewString(), time.Now()
	_ = cm.EventBus.Emit(ctx, types.Event{Type: types.EventType(event.EventAgentToolCall), SessionID: cm.SessionID,
		Data: event.AgentToolCallData{ToolCallID: id, ToolName: tool}})
	finished := false
	return func(outcome string) {
		if finished {
			return
		}
		finished = true
		if ctx.Err() != nil {
			outcome = "cancelled"
		} else if outcome != "done" {
			outcome = "failed"
		}
		_ = cm.EventBus.Emit(ctx, types.Event{Type: types.EventType(event.EventAgentToolResult), SessionID: cm.SessionID,
			Data: event.AgentToolResultData{ToolCallID: id, ToolName: tool, Success: outcome == "done", Duration: time.Since(started).Milliseconds(),
				Data: map[string]interface{}{"outcome": outcome}}})
	}
}
