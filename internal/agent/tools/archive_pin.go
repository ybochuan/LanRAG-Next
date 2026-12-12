package tools

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/mcp"
	"github.com/Tencent/WeKnora/internal/types"
)

type ArchiveCommand struct{ Version, Query string }

// ParseArchiveCommand reads the raw user turn only. A malformed explicit pin
// is still a historical request and must not fall through to current search.
func ParseArchiveCommand(query string) (ArchiveCommand, bool) {
	for _, prefix := range []string{"历史版本 version_id=", "archive version_id="} {
		tail, ok := strings.CutPrefix(strings.TrimSpace(query), prefix)
		if !ok {
			continue
		}
		id, keyword, _ := strings.Cut(tail, " ")
		keyword = strings.TrimSpace(keyword)
		if len(id) != 32 || id != strings.ToLower(id) || keyword == "" || len(keyword) > 512 || strings.Contains(keyword, "version_id=") {
			return ArchiveCommand{}, true
		}
		if _, err := hex.DecodeString(id); err != nil {
			return ArchiveCommand{}, true
		}
		return ArchiveCommand{id, keyword}, true
	}
	return ArchiveCommand{}, false
}

type ArchiveHit struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
	DocumentID      string `json:"document_id"`
	VersionID       string `json:"version_id"`
	ChunkID         string `json:"chunk_id"`
	Title           string `json:"title"`
	State           string `json:"state"`
	Excerpt         string `json:"excerpt"`
}

type archiveTargetKey struct{}

func sameArchiveTool(t *MCPTool, target *types.MCPService) bool {
	return trustedRelatedTool(t) && t.mcpTool.Name == "search_archived_documents" && t.service.ID == target.ID &&
		t.service.TenantID == target.TenantID && bytes.Equal(t.service.AgentRAGScope, target.AgentRAGScope)
}

// PinnedArchive uses the native discovery and invocation proxy, including
// execution policy, approval and the request's actual file/library grant.
// Results are for display only; they are NOT current-answer chunk references.
func (r *ToolRegistry) PinnedArchive(ctx context.Context, cmd ArchiveCommand) []ArchiveHit {
	if r == nil || cmd.Version == "" || cmd.Query == "" {
		return nil
	}
	service, catalog := r.scopedArchiveService(ctx)
	if service == nil {
		return nil
	}
	var scope struct {
		Tenant uint64   `json:"tenant_id"`
		KBs    []string `json:"knowledge_base_ids"`
		Whole  []string `json:"whole_kb_ids"`
		IDs    []string `json:"knowledge_ids"`
	}
	if json.Unmarshal(service.AgentRAGScope, &scope) != nil || scope.Tenant != catalog.tenantID || service.TenantID != scope.Tenant {
		return nil
	}

	raw, _ := json.Marshal(map[string]string{"mode": "describe", "server_id": service.ID, "tool_name": "search_archived_documents"})
	desc, err := r.ExecuteTool(ctx, ToolDiscoverMCPTools, raw)
	var d struct {
		Ref    string `json:"tool_ref"`
		Schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"input_schema"`
	}
	if err != nil || desc == nil || !desc.Success || json.Unmarshal([]byte(desc.Output), &d) != nil || d.Ref == "" || len(d.Schema.Properties["version_id"]) == 0 || !sameArchiveTool(catalog.cachedTool(d.Ref), service) {
		return nil
	}
	raw, _ = json.Marshal(map[string]any{"tool_ref": d.Ref, "arguments": map[string]string{"version_id": cmd.Version, "query": cmd.Query}})
	ctx = context.WithValue(ctx, archiveTargetKey{}, service)
	result, err := r.ExecuteTool(ctx, ToolCallMCPTool, raw)
	if err != nil || result == nil || !result.Success || ctx.Err() != nil {
		return nil
	}
	items, _ := result.Data["content_items"].([]mcp.ContentItem)
	if len(items) != 1 || items[0].Type != "text" {
		return nil
	}
	_, body, ok := strings.Cut(items[0].Text, "\n")
	var hits []ArchiveHit
	if !ok || json.Unmarshal([]byte(body), &hits) != nil || len(hits) == 0 || len(hits) > 8 {
		return nil
	}
	for _, hit := range hits {
		if hit.VersionID != cmd.Version || hit.DocumentID == "" || hit.ChunkID == "" || hit.KnowledgeBaseID == "" ||
			hit.KnowledgeBaseID != hits[0].KnowledgeBaseID || hit.DocumentID != hits[0].DocumentID ||
			!slices.Contains(scope.KBs, hit.KnowledgeBaseID) || (!slices.Contains(scope.Whole, hit.KnowledgeBaseID) && !slices.Contains(scope.IDs, hit.DocumentID)) ||
			(hit.State != "stale" && hit.State != "archived" && hit.State != "superseded") ||
			strings.TrimSpace(hit.Excerpt) == "" || utf8.RuneCountInString(hit.Excerpt) > 1200 {
			return nil
		}
	}
	return hits
}
