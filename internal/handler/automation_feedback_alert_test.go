package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type feedbackAlertKBFixture struct {
	interfaces.KnowledgeBaseService
	kb *types.KnowledgeBase
}

func (f *feedbackAlertKBFixture) GetKnowledgeBaseByIDOnly(_ context.Context, id string) (*types.KnowledgeBase, error) {
	if f.kb.ID == id {
		return f.kb, nil
	}
	return nil, nil
}

func TestFeedbackAlertDeduplicatesReadUnreadAndConcurrentRetry(t *testing.T) {
	const key = "feedback-test-key-more-than-32-bytes"
	const fid = "16ff46e3411f89e89f81e1a79943e2df"
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", key)
	h, db := newDownloadNotificationHandler(t)
	kb := &types.KnowledgeBase{ID: "kb", TenantID: 19, CreatorID: "owner", Name: "KB"}
	h.knowledgeBases = &feedbackAlertKBFixture{kb: kb}
	call := func(k string, tenant int, id string) int {
		body, _ := json.Marshal(map[string]any{"tenant_id": tenant, "knowledge_base_id": "kb", "feedback_id": id})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/test", strings.NewReader(string(body)))
		c.Request.Header.Set("X-AgentRAG-Management-Key", k)
		h.NotifyFeedbackAlert(c)
		return w.Code
	}
	require.Equal(t, 401, call("bad", 19, fid))
	require.Equal(t, 404, call(key, 20, fid))
	kb.CreatorID = ""
	require.Equal(t, 404, call(key, 19, fid))
	kb.CreatorID = "owner"
	var count int64
	require.NoError(t, db.Model(&types.Notification{}).Count(&count).Error)
	require.Zero(t, count)
	require.Equal(t, 200, call(key, 19, fid))
	var first types.Notification
	require.NoError(t, db.First(&first).Error)
	require.Nil(t, first.ReadAt)
	require.Equal(t, "owner", first.UserID)
	require.Equal(t, 200, call(key, 19, fid))
	require.NoError(t, db.Model(&types.Notification{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&types.Notification{}).Where("id = ?", first.ID).Update("read_at", time.Now()).Error)
	const second = "266abd3080916fd424a0dc010db14757"
	var wg sync.WaitGroup
	codes := make(chan int, 12)
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); codes <- call(key, 19, fid) }()
		go func() { defer wg.Done(); codes <- call(key, 19, second) }()
	}
	wg.Wait()
	close(codes)
	for x := range codes {
		require.Equal(t, 200, x)
	}
	var rows []types.Notification
	require.NoError(t, db.Order("source_id").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, first.ID, rows[0].ID)
	require.NotNil(t, rows[0].ReadAt)
	require.Equal(t, second, rows[1].SourceID)
	require.Nil(t, rows[1].ReadAt)
}
