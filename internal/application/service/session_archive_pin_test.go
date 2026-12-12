package service

import (
	"context"
	"testing"

	chatpipeline "github.com/Tencent/WeKnora/internal/application/service/chat_pipeline"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestPinnedArchiveQuickAnswerNeverUsesCurrentPipeline(t *testing.T) {
	plugin := &sessionIdentityPlugin{}
	events := chatpipeline.NewEventManager()
	events.Register(plugin)
	svc := &sessionService{eventManager: events}
	cm := &types.ChatManage{}
	cm.SessionID = "explicit-history"
	cm.Query = "历史版本 version_id=0123456789abcdef0123456789abcdef 差旅"
	require.NoError(t, svc.KnowledgeQAByEvent(context.Background(), cm, plugin.ActivationEvents()))
	require.Empty(t, plugin.seen)
	require.NotNil(t, cm.ChatResponse)
	require.Regexp(t, "(Smart Reasoning|智能推理)", cm.ChatResponse.Content)
	require.Empty(t, cm.MergeResult)
	cm.Query = "2024版差旅办法有变更吗？"
	require.NoError(t, svc.KnowledgeQAByEvent(context.Background(), cm, plugin.ActivationEvents()))
	require.Equal(t, []string{"explicit-history"}, plugin.seen)
}
