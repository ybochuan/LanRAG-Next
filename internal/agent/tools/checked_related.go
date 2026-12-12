package tools

import (
	"context"
	"encoding/json"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
)

func (t *SearchKnowledgeTool) addCheckedRelated(ctx context.Context, out *CheckedKnowledge, scope types.SearchTargets, query, question string) {
	if out == nil || len(out.Refs) == 0 {
		return
	}
	var anchors []extensionbridge.RelatedHit
	for _, r := range out.Refs {
		if v := r.Metadata["source_version_id"]; v != "" {
			anchors = append(anchors, extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.KnowledgeID, VersionID: v}, ChunkID: r.ID})
		}
	}
	if len(anchors) == 0 {
		return
	}
	read := func(ctx context.Context, tenant uint64, kb, doc, pin string) ([]*types.SearchResult, bool, error) {
		if t.chunkService == nil || t.knowledgeService == nil {
			return nil, false, extensionbridge.ErrUnattributed
		}
		body := extensionbridge.NewRelatedBodyReader(t.chunkService.GetRepository(), func(ctx context.Context, _ uint64, id string) (*types.Knowledge, error) {
			return authorizeKnowledgeInSearchTargets(ctx, scope, id, t.knowledgeService)
		})
		if body == nil {
			return nil, false, extensionbridge.ErrUnattributed
		}
		return body(ctx, tenant, kb, doc, pin)
	}
	x := extensionbridge.ExploreCurrentRelations(ctx, anchors, query, question, read)
	applyCheckedRelated(out, x)
}
func applyCheckedRelated(out *CheckedKnowledge, x extensionbridge.RelatedExpansion) {
	out.RelatedStatus = x.Status
	out.RelationHints = nil
	if x.ProjectRequired {
		if out.keepIndependentSources(x.ProjectAnchors) {
			return
		}
		out.Status = "project_required"
		out.FeedbackSources = nil
		out.AttachmentStates = nil
		out.Refs = nil
		out.Policy = ""
		out.Correction = ""
		out.Result = &types.ToolResult{Success: true, Output: "[]", Data: map[string]any{"display_type": "search_results", "count": 0, "results": []map[string]any{}}}
		return
	}
	ss, skipped := extensionbridge.AcceptedRelatedSources(out.Refs, x)
	out.RelationHints = x.Hints
	if len(ss) > 0 {
		rows, ok := out.Result.Data["results"].([]map[string]any)
		if !ok {
			out.Status = "partial_sources"
			return
		}
		out.Policy = strings.TrimSpace(out.Policy + "\n" + extensionbridge.RelatedEvidencePolicy)
		for _, s := range ss {
			out.FeedbackSources = append(out.FeedbackSources, s.Check.FeedbackSources...)
			for _, p := range []string{s.Check.AnnotationPolicy, s.Check.DeadlinePolicy} {
				if p != "" {
					out.Policy += "\n" + p
				}
			}
			if s.Check.CorrectionContent != "" {
				out.Correction = strings.TrimSpace(out.Correction + "\n" + s.Check.CorrectionContent)
			}
			if s.Check.Status == "applied" && out.Status == "checked_no_match" {
				out.Status = "applied"
			}
			for _, r := range s.Rows {
				out.Refs = append(out.Refs, r)
				rows = append(rows, map[string]any{"result_index": len(rows) + 1, "chunk_id": r.ID, "knowledge_id": r.KnowledgeID, "knowledge_base_id": r.KnowledgeBaseID, "knowledge_title": r.KnowledgeTitle, "content": r.Content, "chunk_type": r.ChunkType, "source_kind": r.Metadata["related_source_kind"]})
			}
		}
		b, _ := json.Marshal(rows)
		out.Result.Output = string(b)
		out.Result.Data["results"] = rows
		out.Result.Data["count"] = len(rows)
	}
	if skipped || x.Status == "unavailable" || x.Status == "partial" {
		out.Status = "partial_sources"
	}
}

// A formal supplement can require a project for one exact parent. Never
// replay that parent's text, feedback or cards through an unaffected result.
// Old responses without anchors (or inseparable correction guidance) retain
// the strict clarification path.
func (out *CheckedKnowledge) keepIndependentSources(blocked []extensionbridge.RelatedAnchor) bool {
	if len(blocked) == 0 || out.Result == nil {
		return false
	}
	rows, _ := out.Result.Data["results"].([]map[string]any)
	if len(rows) != len(out.Refs) {
		return false
	}
	gated := make(map[extensionbridge.RelatedAnchor]bool, len(blocked))
	for _, a := range blocked {
		gated[a] = true
	}
	var refs []*types.SearchResult
	var safe []map[string]any
	for i, r := range out.Refs {
		if rows[i]["chunk_id"] != r.ID {
			return false
		}
		a := extensionbridge.RelatedAnchor{KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.KnowledgeID, VersionID: r.Metadata["source_version_id"]}
		if gated[a] {
			if len(r.CorrectionItems) > 0 {
				return false
			}
			continue
		}
		refs = append(refs, r)
		safe = append(safe, rows[i])
	}
	if len(refs) == 0 || len(refs) == len(out.Refs) {
		return false
	}
	for i, row := range safe {
		row["result_index"] = i + 1
	}
	var feedback []types.FeedbackCitationAnchor
	for _, f := range out.FeedbackSources {
		if !gated[extensionbridge.RelatedAnchor{KnowledgeBaseID: f.KnowledgeBaseID, DocumentID: f.DocumentID, VersionID: f.VersionID}] {
			feedback = append(feedback, f)
		}
	}
	out.Refs, out.FeedbackSources = refs, feedback
	body, _ := json.Marshal(safe)
	out.Result = &types.ToolResult{Success: true, Output: string(body), Data: map[string]any{"display_type": "search_results", "count": len(safe), "results": safe}}
	out.Status = "partial_sources"
	out.Policy = strings.TrimSpace(out.Policy + "\n" + projectClarification)
	return true
}
