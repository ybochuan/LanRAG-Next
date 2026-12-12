package tools

import (
	"encoding/json"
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

func TestAgentRelatedConditionalMetadataIsNotAToolResult(t *testing.T) {
	a := extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: "kb-a", DocumentID: "rule", VersionID: "v-rule"}, ChunkID: "c-rule"}
	b := extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: "kb-a", DocumentID: "notice", VersionID: "v-notice"}, ChunkID: "c-notice"}
	native := &types.SearchResult{ID: a.ChunkID, KnowledgeID: a.DocumentID, KnowledgeBaseID: a.KnowledgeBaseID}
	body := &types.SearchResult{ID: b.ChunkID, KnowledgeID: b.DocumentID, KnowledgeBaseID: b.KnowledgeBaseID, ChunkType: "text", Content: "checked excerpt"}
	c := &CheckedKnowledge{Status: "checked_no_match", Refs: []*types.SearchResult{native}, Result: &types.ToolResult{Success: true, Data: map[string]any{"results": []map[string]any{{"chunk_id": native.ID}}}}}
	h := extensionbridge.RelatedHint{Source: b, Target: a, Kind: "conflicts_with", AppliesWhen: "restricted condition", Resolution: "prefer_source", DecisionNote: "private reasoning"}
	applyCheckedRelated(c, extensionbridge.RelatedExpansion{Status: "checked", Hints: []extensionbridge.RelatedHint{h}, Sources: []extensionbridge.RelatedSource{{Anchor: a.RelatedAnchor, Target: b.RelatedAnchor, Kind: h.Kind, Rows: []*types.SearchResult{body}, Check: extensionbridge.EvidenceSliceResult{Status: "checked_no_match"}}}})
	if len(c.RelationHints) != 1 || len(c.Refs) != 2 || c.Refs[0] != native || !strings.Contains(c.Result.Output, "checked excerpt") {
		t.Fatal("missing verified excerpt or hint")
	}
	public, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{h.Kind, h.AppliesWhen, h.Resolution, h.DecisionNote} {
		if strings.Contains(string(public), secret) {
			t.Fatalf("relation detail leaked to tool result: %s", secret)
		}
	}
}

func TestAgentProjectSupplementBlocksOnlyItsFixedAnchor(t *testing.T) {
	parent := checkedRow("A", "p", "pc", "GATED_PARENT").SearchResult
	parent.Metadata = map[string]string{"source_version_id": "v1"}
	other := checkedRow("A", "current", "cc", "INDEPENDENT").SearchResult
	other.Metadata = map[string]string{"source_evidence_kind": "native_current"}
	a := extensionbridge.RelatedAnchor{KnowledgeBaseID: "A", DocumentID: "p", VersionID: "v1"}
	r := &CheckedKnowledge{Status: "checked_no_match", Refs: []*types.SearchResult{parent, other}, FeedbackSources: []types.FeedbackCitationAnchor{{KnowledgeBaseID: "A", DocumentID: "p", VersionID: "v1", ChunkID: "pc"}}, Result: &types.ToolResult{Success: true, Output: "GATED_PARENT", Data: map[string]any{"results": []map[string]any{{"chunk_id": "pc", "content": parent.Content}, {"chunk_id": "cc", "content": other.Content}}}}}
	applyCheckedRelated(r, extensionbridge.RelatedExpansion{Status: "partial", ProjectRequired: true, ProjectAnchors: []extensionbridge.RelatedAnchor{a}})
	if len(r.Refs) != 1 || r.Refs[0] != other || r.Status != "partial_sources" || len(r.FeedbackSources) != 0 || strings.Contains(r.Result.Output, "GATED_PARENT") || !strings.Contains(r.Result.Output, "INDEPENDENT") || r.Result.Data["count"] != 1 || !strings.Contains(r.Policy, "project") {
		t.Fatalf("independent source lost or project-only source escaped: %+v", r)
	}
}
