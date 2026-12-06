package parser

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// A desktop without any authorized document library omits the parser scopes.
// The handler must still start and deny every identity instead of failing the
// whole extension host.
func TestNativeHandlerWithoutScopesDeniesEveryIdentity(t *testing.T) {
	h, err := NewNativeHandler(NativeConfig{UpstreamURL: "http://127.0.0.1:1", APIKey: nativeTestKey, ArtifactRoot: t.TempDir()})
	if err != nil {
		t.Fatalf("an empty scope list must start a deny-all handler: %v", err)
	}
	t.Cleanup(h.Close)
	r := httptest.NewRequest("GET", "/parser/native/v1/health", nil)
	r.Header.Set("Authorization", "Bearer "+nativeTestKey)
	r.Header.Set("X-AgentRAG-Bridge-Version", "1")
	r.Header.Set("X-AgentRAG-Tenant-ID", "7")
	r.Header.Set("X-AgentRAG-KB-ID", "kb-a")
	r.Header.Set("X-AgentRAG-Doc-ID", "doc-a")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Fatalf("a handler without scopes must deny every identity: HTTP %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), nativeTestKey) {
		t.Fatal("the denial leaked the bridge key")
	}
}
