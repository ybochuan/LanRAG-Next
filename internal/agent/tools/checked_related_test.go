package tools

import (
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestAgentRelatedCannotOverrideOrEscalateFromPrimary(t *testing.T) {
	primary := &types.SearchResult{ID: "main", KnowledgeID: "p", KnowledgeBaseID: "A", Score: .6}
	base := func() *CheckedKnowledge {
		return &CheckedKnowledge{Status: "checked_no_match", Refs: []*types.SearchResult{primary}, Result: &types.ToolResult{Success: true, Output: "main", Data: map[string]any{"results": []map[string]any{{"chunk_id": "main"}}}}}
	}
	r := base()
	s := &types.SearchResult{ID: "s1", KnowledgeID: "s", KnowledgeBaseID: "B", ChunkType: "text", Content: "verified additional source"}
	applyCheckedRelated(r, extensionbridge.RelatedExpansion{Status: "checked", Sources: []extensionbridge.RelatedSource{{Target: extensionbridge.RelatedAnchor{KnowledgeBaseID: "B", DocumentID: "s", VersionID: "vs"}, Kind: "context", Rows: []*types.SearchResult{s}, Check: extensionbridge.EvidenceSliceResult{Status: "checked_no_match"}}}})
	if len(r.Refs) != 2 || r.Refs[0] != primary || r.Refs[1].Metadata["source_version_id"] != "vs" || !strings.Contains(r.Result.Output, "verified additional source") || !strings.Contains(r.Result.Output, "context") {
		t.Fatal(r)
	}
	r = base()
	applyCheckedRelated(r, extensionbridge.RelatedExpansion{Status: "partial", ProjectRequired: true})
	if r.Status != "project_required" || len(r.Refs) != 0 || r.Result.Output != "[]" {
		t.Fatal("old primary used instead of project gate", r)
	}
	r = base()
	applyCheckedRelated(r, extensionbridge.RelatedExpansion{Status: "unavailable"})
	if r.Status != "partial_sources" || len(r.Refs) != 1 || r.Result.Output != "main" {
		t.Fatal("unavailable erased native result", r)
	}
}
