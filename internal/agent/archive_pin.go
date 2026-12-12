package agent

import (
	"context"
	"strings"
	"time"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/types"
)

// An explicit historical lookup is a terminal read, not a current RAG
// candidate. Neither a model nor a later search can substitute a newer source.
func (e *AgentEngine) answerPinnedArchive(ctx context.Context, state *types.AgentState, cmd agenttools.ArchiveCommand, sessionID, messageID string) error {
	const timeout = 5 * time.Second
	toolCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	principal, _ := types.PrincipalFromContext(ctx)
	toolCtx = agenttools.WithToolExecContext(toolCtx, &agenttools.ToolExecContext{SessionID: sessionID, AssistantMessageID: messageID, EventBus: e.eventBus, ToolCallID: generateEventID("archive"), UserID: principal.StorageID(), ApprovalCtx: toolCtx, ExecTimeout: timeout, Mode: e.mode})
	hits := e.toolRegistry.PinnedArchive(toolCtx, cmd)
	if err := ctx.Err(); err != nil {
		return err
	}
	text, status := renderPinnedArchive(strings.HasPrefix(types.LanguageFromContextOrDefault(ctx), "zh"), hits)
	e.finishGlobalKnowledgeMessage(ctx, state, sessionID, text, status)
	return nil
}

func renderPinnedArchive(zh bool, hits []agenttools.ArchiveHit) (string, string) {
	if len(hits) == 0 {
		if zh {
			return "未找到可核对的指定历史原文，未使用当前版本代替。请检查可读范围、完整的版本 ID 和原文关键词。", "archive_unavailable"
		}
		return "No verifiable historical excerpt was found. No current version was substituted. Check your selection, complete version ID and exact keyword.", "archive_unavailable"
	}
	h := hits[0]
	// Use a fence longer than any backtick run, including in the title.
	// Document Markdown and raw HTML must remain inert, not clickable actions.
	var text strings.Builder
	text.WriteString(h.Title + "\nkb=" + h.KnowledgeBaseID + "  document=" + h.DocumentID + "\nversion_id=" + h.VersionID + "\n")
	for _, hit := range hits {
		text.WriteString("\nchunk=" + hit.ChunkID + "\n" + hit.Excerpt + "\n")
	}
	heading := "Historical excerpts only. Not a current rule."
	if zh {
		heading = "以下为指定历史版本的原文摘录，不能作为现行依据。"
	}
	longest, run := 2, 0
	for _, r := range text.String() {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	return heading + "\n\n" + fence + "text\n" + text.String() + fence, "archive_excerpt"
}
