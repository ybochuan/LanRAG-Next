package agent

import (
	"context"
	"encoding/json"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestGlobalKnowledgeAnswerRelationUsesOnlyModelVisibleSourceAndTarget(t *testing.T) {
	for _, stale := range []bool{false, true} {
		ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
		ctx, _ = extensionbridge.BeginSourceRunForTargets(ctx, "owner", "session", "attempt", types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-a", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-b", TenantID: 7}})
		ctx = WithKnowledgeEvidence(ctx, false, "Which rule applies?", "")
		model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "answer", Done: true, FinishReason: "stop"}}}}}
		e := newTestEngine(t, model)
		e.toolRegistry = agenttools.NewToolRegistry()
		checked := &agenttools.CheckedKnowledge{Status: "checked_no_match"}
		var rows []map[string]any
		var hits []extensionbridge.RelatedHit
		for _, id := range []string{"rule", "notice"} {
			h := extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: "kb-a", DocumentID: "doc-" + id + "-opaque", VersionID: "v-" + id}, ChunkID: "c-" + id}
			hits = append(hits, h)
			body := "checked body " + id
			checked.Refs = append(checked.Refs, &types.SearchResult{ID: h.ChunkID, KnowledgeID: h.DocumentID, KnowledgeBaseID: "kb-a", ChunkType: "text", Content: body, Metadata: map[string]string{"source_version_id": h.VersionID}})
			checked.FeedbackSources = append(checked.FeedbackSources, types.FeedbackCitationAnchor{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: h.DocumentID, ChunkID: h.ChunkID, VersionID: h.VersionID, ContentHash: types.FeedbackCitationContentHash(body)})
			rows = append(rows, map[string]any{"chunk_id": h.ChunkID, "knowledge_id": h.DocumentID, "knowledge_base_id": "kb-a", "knowledge_title": "doc " + id, "content": body, "chunk_type": "text"})
		}
		if stale {
			checked.FeedbackSources[1].VersionID = "changed"
		}
		raw, _ := json.Marshal(rows)
		checked.Result = &types.ToolResult{Success: true, Output: string(raw), Data: map[string]any{"display_type": "search_results", "results": rows, "count": len(rows)}}
		checked.RelationHints = []extensionbridge.RelatedHint{{Source: hits[1], Target: hits[0], Kind: "conflicts_with", AppliesWhen: "night-only"}}
		for _, kind := range []string{"amends", "interprets", "repeals", "cites", "explains_more", "reading_note"} {
			h := extensionbridge.RelatedHint{Source: hits[1], Target: hits[0], Kind: kind}
			if kind == "repeals" {
				h.EffectiveAtMS = 4102444800000
			}
			checked.RelationHints = append(checked.RelationHints, h)
		}
		for _, role := range [][2]string{{"supersedes", "published"}, {"split_from", "published"}, {"derived_from", "projection_only"}, {"rendition_of", "binding_only"}, {"repeals", "applied"}} {
			checked.RelationHints = append(checked.RelationHints, extensionbridge.RelatedHint{Source: hits[1], Kind: role[0], SourceStatus: role[1]})
		}
		search := &preparedGlobalSearch{evidenceSearchStub: evidenceSearchStub{BaseTool: agenttools.NewBaseTool(agenttools.ToolSearchKnowledge, "fixture", json.RawMessage(`{"type":"object"}`))}, result: checked}
		e.toolRegistry.RegisterTool(search)
		state := &types.AgentState{}
		req := ctx.Value(knowledgeEvidenceKey{}).(knowledgeEvidenceRequest)
		require.NoError(t, e.globalKnowledgeAnswer(ctx, state, req, "session", "msg", search))
		require.Equal(t, 1, model.callCount)
		call, _ := json.Marshal(model.calls[0])
		text := string(call)
		require.Contains(t, text, "checked body rule")
		require.Contains(t, text, "checked body notice")
		require.NotContains(t, checked.Result.Output, "night-only")
		for _, want := range []string{"checked_source_roles", "supersedes", "split_from", "derived_from", "rendition_of", "applied", "scheduled_for_utc", "2100-01-01T00:00:00Z", "amends", "interprets", "cites", "explains_more", "reading_note"} {
			require.NotContains(t, checked.Result.Output, want)
			if stale {
				require.NotContains(t, text, want)
			} else {
				require.Contains(t, text, want)
			}
		}
		if stale {
			require.NotContains(t, text, "night-only")
			require.Equal(t, "partial_sources", checked.Status)
		} else {
			require.Contains(t, text, "night-only")
			require.Contains(t, text, "awaiting_resolution")
			require.Contains(t, text, "never choose an unresolved winner")
			require.Contains(t, text, "chunk://")
		}
	}
}
