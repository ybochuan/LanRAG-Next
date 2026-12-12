package session

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestQuickAnswerFeedbackCitationAtSave(t *testing.T) {
	for _, mode := range []string{"ok", "cancelled", "not-consumed", "card-only", "foreign"} {
		t.Run(mode, func(t *testing.T) {
			messages := &imageCompletionMessages{}
			h := &Handler{messageService: messages, streamManager: &imageCompletionStream{}}
			bus := event.NewEventBus()
			ref := &types.SearchResult{ID: "chunk", KnowledgeID: "doc", KnowledgeBaseID: "kb", Content: "original", ChunkType: "text", ChunkIndex: 5, Metadata: map[string]string{"source_version_id": "fixed"}}
			msg := &types.Message{ID: "m", SessionID: "s", Role: "assistant", Content: `answer <kb doc="D" chunk_id="chunk" kb_id="kb" />`, KnowledgeReferences: types.References{ref}}
			proof := []types.FeedbackCitationAnchor{{TenantID: 7, KnowledgeBaseID: "kb", DocumentID: "doc", ChunkID: "chunk", VersionID: "fixed", ContentHash: types.FeedbackCitationContentHash("original")}}
			ctx, cancel := context.WithCancel(types.WithExecutionTenant(t.Context(), 7))
			defer cancel()
			sh := h.setupStreamHandler(ctx, "s", "m", "req", 7, time.Now(), msg, bus)
			switch mode {
			case "cancelled":
				cancel()
			case "not-consumed":
				proof = nil
			case "card-only":
				msg.Content = "Download: [D](/attachment/chunk)"
			case "foreign":
				proof[0].TenantID = 8
			}
			h.completeQuickAnswerTurn(ctx, &sseStreamContext{eventBus: bus, streamHandler: sh, assistantMessage: msg}, "", "", proof...)
			require.NotNil(t, messages.saved)
			if mode != "ok" {
				require.Empty(t, messages.saved.ExecutionContext.FeedbackCitationAnchors)
				return
			}
			pins := messages.saved.CurrentFeedbackCitations(7)
			require.Len(t, pins, 1)
			require.Equal(t, 5, pins[0].ChunkIndex)
			require.Equal(t, "fixed", pins[0].VersionID)
		})
	}
}
