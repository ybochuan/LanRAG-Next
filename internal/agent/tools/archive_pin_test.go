package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/mcp"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

const testArchivePin = "0123456789abcdef0123456789abcdef"

func TestArchiveCommandRequiresExplicitUserPin(t *testing.T) {
	for _, q := range []string{"查2024版差旅", "上一版还有吗？", "原版是什么？", "version_id 字段含义？", "@file Travel", "历史版本 2024"} {
		_, ok := ParseArchiveCommand(q)
		require.False(t, ok, q)
	}
	for _, q := range []string{"历史版本 version_id=" + testArchivePin + " 差旅 预算", "archive version_id=" + testArchivePin + " 差旅 预算"} {
		cmd, ok := ParseArchiveCommand(q)
		require.True(t, ok)
		require.Equal(t, testArchivePin, cmd.Version)
		require.Equal(t, "差旅 预算", cmd.Query)
	}
	for _, q := range []string{"历史版本 version_id=0123456789abcdef 差旅", "历史版本 version_id=" + testArchivePin, "历史版本 version_id=" + testArchivePin + " 差旅 version_id=" + testArchivePin} {
		cmd, ok := ParseArchiveCommand(q)
		require.True(t, ok)
		require.Empty(t, cmd.Version)
	}
}

func TestPinnedArchiveUsesAuthorizedProxyAndRejectsLegacyResults(t *testing.T) {
	ctx := catalogTestContext()
	key := strings.Repeat("k", 32)
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", key)
	t.Setenv("AGENTRAG_BUILTIN_MCP", "1")
	url := "http://127.0.0.1:8090/mcp"
	s := RelatedMCPServiceScope(&types.MCPService{ID: "builtin", Name: "AgentRAG", Enabled: true, TenantID: 7, URL: &url, TransportType: types.MCPTransportHTTPStreamable, AuthConfig: &types.MCPAuthConfig{AuthType: types.MCPAuthBearer, Token: key}}, types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "legal", KnowledgeIDs: []string{"old"}}})
	require.True(t, mcp.IsDesktopHostMCP(s))
	gate := &catalogPolicy{disabled: map[string]bool{}}
	r := NewToolRegistry()
	installMCPCatalog(r, newMCPCatalog(ctx, []*types.MCPService{s}, gate, func(_ context.Context, s *types.MCPService, _ bool) ([]*MCPTool, error) {
		return []*MCPTool{NewMCPTool(s, &types.MCPTool{Name: "search_archived_documents", InputSchema: json.RawMessage(`{"type":"object","properties":{"version_id":{"type":"string"},"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`)}, nil, gate, 0)}, nil
	}, nil))
	var count int
	var cancelLate context.CancelFunc
	body := `[{"knowledge_base_id":"legal","document_id":"old","chunk_id":"c1","title":"Travel","version_id":"` + testArchivePin + `","state":"superseded","excerpt":"Travel 50000"}]`
	answer := body
	r.SetMCPCallGuard(func(_ context.Context, service, tool string, args json.RawMessage) (*types.ToolResult, error) {
		count++
		if cancelLate != nil {
			cancelLate()
		}
		require.Equal(t, "builtin", service)
		require.Equal(t, "search_archived_documents", tool)
		require.JSONEq(t, `{"query":"Travel","version_id":"`+testArchivePin+`"}`, string(args))
		return &types.ToolResult{Success: true, Data: map[string]any{"content_items": []mcp.ContentItem{{Type: "text", Text: "archive warning\n" + answer}}}}, nil
	})
	cmd, _ := ParseArchiveCommand("历史版本 version_id=" + testArchivePin + " Travel")
	hits := r.PinnedArchive(ctx, cmd)
	require.Len(t, hits, 1)
	require.Equal(t, "Travel 50000", hits[0].Excerpt)
	require.Equal(t, 1, count)
	for _, wrong := range []string{
		`[{"document_id":"old","chunk_id":"c1","state":"stale","excerpt":"legacy"}]`, "[]",
		strings.Replace(body, "old", "outside", 1), strings.Replace(body, "legal", "outside", 1), strings.Replace(body, testArchivePin, strings.Repeat("a", 32), 1), strings.Replace(body, "superseded", "active", 1),
	} {
		answer = wrong
		require.Empty(t, r.PinnedArchive(ctx, cmd))
	}
	answer = body
	late, cancel := context.WithCancel(ctx)
	cancelLate = cancel
	require.Empty(t, r.PinnedArchive(late, cmd))
	require.ErrorIs(t, late.Err(), context.Canceled)
	cancelLate = nil
	n := count
	require.Empty(t, r.PinnedArchive(context.WithValue(ctx, types.TenantIDContextKey, uint64(99)), cmd))
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", strings.Repeat("b", 32))
	require.Empty(t, r.PinnedArchive(ctx, cmd))
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", key)
	// A normal model-generated call cannot manufacture an exact user pin.
	tool, _ := r.GetTool(ToolDiscoverMCPTools)
	catalog := tool.(*MCPDiscoverTool).catalog
	targets, _, err := catalog.snapshot(ctx, s.ID, false)
	require.NoError(t, err)
	args, _ := json.Marshal(map[string]any{"tool_ref": mcpToolRef(targets[0]), "arguments": map[string]string{"version_id": cmd.Version, "query": cmd.Query}})
	result, _ := r.ExecuteTool(ctx, ToolCallMCPTool, args)
	require.False(t, result.Success)
	require.Equal(t, n, count)
	gate.disabled["builtin/search_archived_documents"] = true
	require.Empty(t, r.PinnedArchive(ctx, cmd))
	require.Equal(t, n, count)
	gate.disabled["builtin/search_archived_documents"] = false
	targets[0].mcpTool.InputSchema = json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`)
	require.Empty(t, r.PinnedArchive(ctx, cmd))
	require.Equal(t, n, count)
}
