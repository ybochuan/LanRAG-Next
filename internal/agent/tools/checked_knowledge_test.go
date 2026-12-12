package tools

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func checkedRow(kb, doc, id, body string) *searchResultWithMeta {
	return &searchResultWithMeta{KnowledgeBaseID: kb, SearchResult: &types.SearchResult{ID: id, KnowledgeID: doc, KnowledgeBaseID: kb, KnowledgeTitle: "Policy", KnowledgeFilename: doc + ".txt", ChunkType: string(types.ChunkTypeText), Content: body, Metadata: map[string]string{"related_attachments": "OLD_DESCRIPTOR_MARKER"}}}
}
func TestCheckedNativeHitsPreserveOrderAndIsolateUnavailableLibrary(t *testing.T) {
	rows := []*searchResultWithMeta{checkedRow("B", "annex", "bc", "B_ANNEX"), checkedRow("A", "policy", "ac", "A_RULE"), checkedRow("A", "annex", "aa", "A_ANNEX")}
	for _, tc := range []struct {
		name   string
		allow  map[string]bool
		want   []string
		status string
	}{{"both", map[string]bool{"A": true, "B": true}, []string{"B_ANNEX", "A_RULE", "A_ANNEX"}, "applied"}, {"partial", map[string]bool{"A": true}, []string{"A_RULE", "A_ANNEX"}, "partial_sources"}, {"none", nil, nil, "unavailable"}} {
		t.Run(tc.name, func(t *testing.T) {
			calls := map[string]int{}
			res := checkedKnowledgeResults(t.Context(), rows, "ask", "ask", func(_ context.Context, kb string, ins []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				calls[kb]++
				if !tc.allow[kb] {
					return extensionbridge.EvidenceSliceResult{}, errors.New("unavailable")
				}
				v := extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{}, CorrectionContent: "checked-" + kb}
				for _, i := range ins {
					v.Versions[i.DocumentID] = "v-" + kb
				}
				return v, nil
			}, false)
			require.Equal(t, map[string]int{"A": 1, "B": 1}, calls)
			require.Equal(t, tc.status, res.Status)
			var got []string
			for _, ref := range res.Refs {
				got = append(got, ref.Content)
				require.Equal(t, "v-"+ref.KnowledgeBaseID, ref.Metadata["source_version_id"])
			}
			require.Equal(t, tc.want, got)
			raw, _ := json.Marshal(res)
			require.NotContains(t, string(raw), "OLD_DESCRIPTOR_MARKER")
			if !tc.allow["B"] {
				require.NotContains(t, string(raw), "B_ANNEX")
				require.NotContains(t, res.Correction, "checked-B")
			}
		})
	}
}
func TestCheckedDownloadsAskForBoundCardsUsingOnlyVerifiedParent(t *testing.T) {
	r := checkedRow("A", "parent", "a", "text").SearchResult
	r.Metadata = map[string]string{"source_version_id": "verified-parent"}
	targets := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}}
	states := attachCheckedDownloads(t.Context(), []*types.SearchResult{r}, targets, func(_ context.Context, kb string, pins map[string]string, rows []*types.SearchResult, ts types.SearchTargets) extensionbridge.BoundAttachmentState {
		require.Equal(t, "A", kb)
		require.Equal(t, map[string]string{"parent": "verified-parent"}, pins)
		require.Equal(t, targets, ts)
		require.Len(t, rows, 1)
		return extensionbridge.BoundAttachmentsComplete
	})
	require.Equal(t, extensionbridge.BoundAttachmentsComplete, states["A"])
}
func TestAmbiguousNativeChunkHandleCannotCrossLibrary(t *testing.T) {
	rows := []*searchResultWithMeta{checkedRow("A", "a", "same", "from A"), checkedRow("B", "b", "same", "from B")}
	out := checkedKnowledgeResults(t.Context(), rows, "q", "q", func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
		t.Fatal("ambiguous chunk passed to checker")
		return extensionbridge.EvidenceSliceResult{}, nil
	}, false)
	require.Empty(t, out.Refs)
	require.Equal(t, "unavailable", out.Status)
}

func TestCheckedNativeMaterialNeverFallsBackToMergedText(t *testing.T) {
	r := checkedRow("B", "b", "bc", "MIXED")
	r.ContentRewritten = true
	out := checkedKnowledgeResults(t.Context(), []*searchResultWithMeta{r}, "x", "x", func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
		t.Fatal("merged text submitted as native")
		return extensionbridge.EvidenceSliceResult{}, nil
	}, false)
	require.Equal(t, "unavailable", out.Status)
	require.Empty(t, out.Refs)
	require.False(t, strings.Contains(out.Result.Output, "MIXED"))
}

func TestCheckedSearchDerivedSummariesAreNotDocumentEvidence(t *testing.T) {
	a := checkedRow("A", "a", "a-text", "ORIGINAL_A")
	b := checkedRow("B", "b", "b-text", "ORIGINAL_B")
	summary := func(kb, doc string) *searchResultWithMeta {
		r := checkedRow(kb, doc, doc+"-summary", "UNVERIFIED_SUMMARY_"+doc)
		r.ChunkType = string(types.ChunkTypeSummary)
		return r
	}
	for _, tc := range []struct {
		name        string
		rows        []*searchResultWithMeta
		refs, calls int
		status      string
	}{
		{"same documents", []*searchResultWithMeta{summary("B", "b"), a, summary("A", "a"), b}, 2, 2, "checked_no_match"},
		{"summary only document, same KB", []*searchResultWithMeta{a, summary("A", "other")}, 1, 1, "partial_sources"},
		{"summary only KB", []*searchResultWithMeta{a, summary("B", "b")}, 1, 1, "partial_sources"},
		{"no original", []*searchResultWithMeta{summary("A", "a"), summary("B", "b")}, 0, 0, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			result := checkedKnowledgeResults(t.Context(), tc.rows, "q", "q", func(_ context.Context, kb string, inputs []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				calls++
				versions := map[string]string{}
				for _, i := range inputs {
					require.NotContains(t, i.ChunkID, "summary")
					versions[i.DocumentID] = "current-" + kb
				}
				return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: versions}, nil
			}, false)
			require.Equal(t, tc.calls, calls)
			require.Equal(t, tc.status, result.Status)
			require.Len(t, result.Refs, tc.refs)
			raw, err := json.Marshal(result)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "UNVERIFIED_SUMMARY")
			if tc.refs > 0 {
				require.Equal(t, a.ID, result.Refs[0].ID)
			}
			if tc.refs == 2 {
				require.Equal(t, b.ID, result.Refs[1].ID)
			}
		})
	}
}

func TestCheckedProjectRequiredSlices(t *testing.T) {
	blocked := checkedRow("B", "restricted", "bc", "NEEDS_PROJECT_BODY")
	verified := checkedRow("A", "rule", "ac", "UNRELATED_RULE")
	summary := checkedRow("B", "restricted", "bs", "NEEDS_PROJECT_SUMMARY")
	summary.ChunkType = string(types.ChunkTypeSummary)
	for _, tc := range []struct {
		name   string
		rows   []*searchResultWithMeta
		status string
		refs   int
	}{
		{"only project", []*searchResultWithMeta{blocked}, "project_required", 0},
		{"project plus summary of same document", []*searchResultWithMeta{summary, blocked}, "project_required", 0},
		{"mixed separately verified", []*searchResultWithMeta{blocked, verified}, "partial_sources", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := checkedKnowledgeResults(t.Context(), tc.rows, "q", "q", func(_ context.Context, kb string, _ []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				if kb == "B" {
					return extensionbridge.EvidenceSliceResult{Status: "project_required", Versions: map[string]string{"restricted": "v"}, DeadlinePolicy: "NEEDS_PROJECT_POLICY", CorrectionContent: "NEEDS_PROJECT_CORRECTION"}, nil
				}
				return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"rule": "vA"}}, nil
			}, false)
			raw, err := json.Marshal(result)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "NEEDS_PROJECT")
			require.Equal(t, tc.status, result.Status)
			require.Len(t, result.Refs, tc.refs)
			if tc.refs > 0 {
				require.Equal(t, "UNRELATED_RULE", result.Refs[0].Content)
			}
		})
	}
}

func TestCurrentEvidenceIsolatesUnsafeAndUnversionedPerDocument(t *testing.T) {
	bad := checkedRow("A", "current", "bad", "UNSAFE_MERGED")
	bad.ContentRewritten = true
	rows := []*searchResultWithMeta{
		checkedRow("A", "retired", "r", "RETIRED"),
		checkedRow("A", "current", "c", "CURRENT"), bad,
		checkedRow("A", "fixed", "f", "PINNED"),
		checkedRow("B", "sibling", "s", "SIBLING"),
		checkedRow("A", "dup", "collision", "UNSAFE_DUP"),
		checkedRow("B", "dup2", "collision", "UNSAFE_DUP2"),
	}
	var calls []string
	out := checkedKnowledgeResults(t.Context(), rows, "ask", "ask", func(_ context.Context, kb string, ins []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
		calls = append(calls, kb)
		for _, in := range ins {
			require.NotContains(t, []string{"bad", "collision"}, in.ChunkID)
		}
		if kb == "B" {
			return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"sibling": "v2"}}, nil
		}
		return extensionbridge.EvidenceSliceResult{CurrentEvidence: true, CurrentDocumentIDs: []string{"current"}, UnavailableDocumentIDs: []string{"retired"}, Status: "checked_no_match", Versions: map[string]string{"fixed": "v1"}}, nil
	}, false)
	require.Equal(t, []string{"A", "B"}, calls)
	require.Equal(t, "partial_sources", out.Status)
	require.Len(t, out.Refs, 3)
	require.Equal(t, "CURRENT", out.Refs[0].Content)
	require.Equal(t, map[string]string{"source_evidence_kind": "native_current"}, out.Refs[0].Metadata)
	require.Empty(t, out.Refs[0].CorrectionItems)
	require.Equal(t, "v1", out.Refs[1].Metadata["source_version_id"])
	require.Equal(t, "SIBLING", out.Refs[2].Content)
	require.NotContains(t, out.Result.Output, "UNSAFE")
	require.NotContains(t, out.Result.Output, "RETIRED")
	require.Empty(t, out.FeedbackSources)
	var lookups int
	attachCheckedDownloads(t.Context(), out.Refs, nil, func(_ context.Context, kb string, pins map[string]string, refs []*types.SearchResult, _ types.SearchTargets) extensionbridge.BoundAttachmentState {
		lookups++
		require.Len(t, refs, 1)
		require.NotContains(t, pins, "current")
		require.NotEqual(t, "current", refs[0].KnowledgeID)
		return extensionbridge.BoundAttachmentsComplete
	})
	require.Equal(t, 2, lookups)
}
func TestUnversionedNativeHitRequiresCurrentContract(t *testing.T) {
	for _, optedIn := range []bool{false, true} {
		out := checkedKnowledgeResults(t.Context(), []*searchResultWithMeta{checkedRow("A", "current", "c", "body")}, "ask", "ask", func(_ context.Context, kb string, ins []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
			return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", CurrentEvidence: optedIn, CurrentDocumentIDs: []string{"current"}}, nil
		}, false)
		require.Equal(t, optedIn, len(out.Refs) > 0)
		if optedIn {
			require.Equal(t, "checked_no_match", out.Status)
		}
	}
}

func TestCurrentProjectAndPinDoNotSuppressIndependentSameLibrary(t *testing.T) {
	rows := []*searchResultWithMeta{checkedRow("A", "governed", "g", "PROJECT_ONLY"), checkedRow("A", "current", "c", "INDEPENDENT"), checkedRow("A", "stale", "s", "PIN_CONFLICT")}
	rows[2].Metadata["source_version_id"] = "old"
	out := checkedKnowledgeResults(t.Context(), rows, "ask", "ask", func(_ context.Context, kb string, ins []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
		return extensionbridge.EvidenceSliceResult{Status: "project_required", CurrentEvidence: true, CurrentDocumentIDs: []string{"current", "stale"}, Versions: map[string]string{"governed": "v1"}}, nil
	}, false)
	require.Equal(t, "partial_sources", out.Status)
	require.Len(t, out.Refs, 1)
	require.Equal(t, "INDEPENDENT", out.Refs[0].Content)
	require.NotContains(t, out.Result.Output, "PROJECT_ONLY")
	require.NotContains(t, out.Result.Output, "PIN_CONFLICT")
}
