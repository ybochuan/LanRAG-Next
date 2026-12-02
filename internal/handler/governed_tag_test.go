package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGovernedTagWriterRequiresBothCredentialsAndScope(t *testing.T) {
	secret := strings.Repeat("t", 32)
	t.Setenv("AGENTRAG_NATIVE_TAG_GOVERNANCE", "1")
	t.Setenv("AGENTRAG_TENANT_ID", "7")
	t.Setenv("AGENTRAG_KB_IDS", "kb,other")
	t.Setenv("AGENTRAG_NATIVE_TAG_WRITE_KEY", secret)
	t.Setenv("AGENTRAG_NATIVE_TAG_WRITER_KEY_ID", "5")
	for _, tc := range []struct {
		label, address, key, kb, version string
		tenant                           uint64
		machine, allowed                 bool
	}{
		{"paired", "127.0.0.1:30000", secret, "kb", "1", 7, true, true},
		{"ordinary key", "127.0.0.1:30000", "", "kb", "1", 7, true, false},
		{"ordinary user", "127.0.0.1:30000", secret, "kb", "1", 7, false, false},
		{"nonlocal", "192.0.2.1:30000", secret, "kb", "1", 7, true, false},
		{"other tenant", "127.0.0.1:30000", secret, "kb", "1", 8, true, false},
		{"outside app scope", "127.0.0.1:30000", secret, "external", "1", 7, true, false},
		{"outside key scope", "127.0.0.1:30000", secret, "other", "1", 7, true, false},
		{"wrong version", "127.0.0.1:30000", secret, "kb", "2", 7, true, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			req := httptest.NewRequest("PUT", "/", nil)
			req.RemoteAddr = tc.address
			req.Header.Set("X-AgentRAG-Native-Tag-Key", tc.key)
			req.Header.Set("X-AgentRAG-Bridge-Version", tc.version)
			ctx := types.WithCaller(req.Context(), types.Caller{TenantID: tc.tenant})
			if tc.machine {
				ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{KeyID: 5, ScopeType: types.APIKeyScopeTenant, KnowledgeBaseIDs: types.StringArray{"kb"}})
			}
			c.Request = req.WithContext(ctx)
			if tc.allowed {
				require.NoError(t, authorizeNativeTagWrite(c, tc.kb))
			} else {
				require.Error(t, authorizeNativeTagWrite(c, tc.kb))
			}
		})
	}
}
