package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// The global Agent searches both libraries. The first text chunk in A also
// comes back as the original pinned by an active correction (score zero).
func TestCheckedAgentCorrectionOverlap(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}}
	for _, mode := range []string{"active", "withdrawn between checks", "different approval between checks", "new version between checks"} {
		t.Run(mode, func(t *testing.T) {
			ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", ts)
			native := []*types.SearchResult{
				checkedRow("A", "a", "a0", "Onsite checklist").SearchResult,
				checkedRow("A", "a", "a1", "Processing conditions").SearchResult,
				checkedRow("B", "b", "b0", "Customer signature").SearchResult,
				checkedRow("B", "b", "b1", "Filing requirements").SearchResult,
			}
			for i, r := range native {
				r.ChunkIndex = i % 2
				r.Score = 1 - float64(i)/10
			}
			source := *native[0]
			source.Score = 0
			source.Metadata = map[string]string{"source_version_id": "v1"}
			ev := extensionbridge.EvidenceSliceResult{
				Status: "applied", Versions: map[string]string{"a": "v1"}, CorrectionContent: "Approved name",
				CorrectionItems: []types.CorrectionReference{{ID: "fb", Revision: 3, DocumentID: "a", VersionID: "v1", ChunkID: "a0"}},
			}
			search := NewSearchKnowledgeTool(&stubKnowledgeBaseService{results: native}, nil, nil, ts, nil, &config.Config{Conversation: &config.ConversationConfig{}})
			probes := 0
			search.recovery = func(_ context.Context, _ types.SearchTargets, _ []*types.KnowledgeBase, hits []string, _, _ string) extensionbridge.CorrectionEvidence {
				probes++
				require.ElementsMatch(t, []string{"A", "B"}, hits)
				return extensionbridge.CorrectionEvidence{Status: "applied", Rows: []*types.SearchResult{&source}, Checked: []extensionbridge.EvidenceSliceResult{ev}}
			}
			reg := NewToolRegistry()
			reg.RegisterTool(search)
			got, err := reg.searchCheckedKnowledge(ctx, "ask", "original", func(_ context.Context, kb string, _ []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				if kb == "B" {
					return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"b": "vB"}}, nil
				}
				out := ev
				switch mode {
				case "withdrawn between checks":
					out.Status = "checked_no_match"
					out.CorrectionContent = ""
					out.CorrectionItems = nil
				case "different approval between checks":
					changed := ev.CorrectionItems[0]
					changed.Revision++
					out.CorrectionItems = []types.CorrectionReference{changed}
				case "new version between checks":
					out.Versions = map[string]string{"a": "v2"}
				}
				return out, nil
			})
			require.NoError(t, err)
			require.Equal(t, 1, probes)
			if mode != "active" {
				require.Equal(t, "partial_sources", got.Status)
				require.Empty(t, got.Correction)
				require.NotContains(t, got.Result.Output, "Onsite checklist")
				require.Len(t, got.Refs, 2)
				return
			}
			require.Equal(t, 4, got.Result.Data["count"])
			require.Equal(t, 1, strings.Count(got.Result.Output, "Onsite checklist"))
			require.Len(t, got.Refs, 4)
			rows := got.Result.Data["results"].([]map[string]any)
			require.Len(t, rows, 4)
			for i, want := range native {
				require.Equal(t, want.ID, rows[i]["chunk_id"])
				require.Equal(t, want.ID, got.Refs[i].ID)
				require.Equal(t, want.Score, got.Refs[i].Score)
			}
			require.Equal(t, "applied", got.Status)
			require.Equal(t, "v1", got.Refs[0].Metadata["source_version_id"])
			require.Equal(t, ev.CorrectionItems, got.Refs[0].CorrectionItems)
			require.Equal(t, ev.CorrectionContent, got.Correction)
		})
	}
}

func TestRecoveredAgentPinsReserveOnlyUniqueSlots(t *testing.T) {
	first := checkedRow("A", "a", "a0", "repeated text")
	second := checkedRow("B", "b", "b0", "ordinary")
	tail := checkedRow("A", "a", "a1", "tail correction")
	tail.ChunkIndex = 1
	tail.Score = .7
	recovered := *tail.SearchResult
	recovered.Score = 0
	recovered.Metadata = map[string]string{"source_version_id": "v1"}
	other := checkedRow("A", "a", "a2", "repeated text").SearchResult
	other.ChunkIndex = 2
	other.Metadata = map[string]string{"source_version_id": "v1"}
	// A matched pin at the end of a full page must retain its native rank
	// and score even as one truly new pin displaces an unpinned row.
	got := mergeRecoveredSources([]*searchResultWithMeta{first, second, tail}, []*types.SearchResult{&recovered, &recovered, other}, "ask", 3)
	require.Len(t, got, 3)
	require.Same(t, first, got[0])
	require.Same(t, tail, got[1])
	require.Same(t, other, got[2].SearchResult)
	require.Equal(t, "correction", got[2].QueryType)
	require.Equal(t, "ask", got[2].SourceQuery)
	got = mergeRecoveredSources([]*searchResultWithMeta{first, second, tail}, []*types.SearchResult{&recovered}, "ask", 3)
	require.Equal(t, []*searchResultWithMeta{first, second, tail}, got)
	another := recovered
	another.Metadata = map[string]string{"source_version_id": "v2"}
	got = mergeRecoveredSources([]*searchResultWithMeta{tail}, []*types.SearchResult{&recovered, &another}, "ask", 3)
	require.Len(t, got, 2)
	require.Same(t, tail, got[0])
	require.Same(t, &another, got[1].SearchResult)
}

func TestAgentRecoveryDoesNotCollapseDistinctSources(t *testing.T) {
	base := checkedRow("A", "a", "a0", "same text")
	base.Metadata = map[string]string{"source_version_id": "v1"}
	for name, mutate := range map[string]func(*types.SearchResult){
		"library":  func(r *types.SearchResult) { r.KnowledgeBaseID = "B" },
		"document": func(r *types.SearchResult) { r.KnowledgeID = "b" },
		"chunk":    func(r *types.SearchResult) { r.ID = "a1" },
		"version":  func(r *types.SearchResult) { r.Metadata = map[string]string{"source_version_id": "v2"} },
		"revision": func(r *types.SearchResult) { r.ContentRevision++ },
		"body":     func(r *types.SearchResult) { r.Content = "changed text" },
	} {
		t.Run(name, func(t *testing.T) {
			pin := *base.SearchResult
			mutate(&pin)
			got := mergeRecoveredSources([]*searchResultWithMeta{base}, []*types.SearchResult{&pin}, "ask", 2)
			require.Len(t, got, 2)
			require.Same(t, base, got[0])
			require.Same(t, &pin, got[1].SearchResult)
		})
	}
}
