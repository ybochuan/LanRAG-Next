package extensionbridge

import (
	"context"
	"github.com/Tencent/WeKnora/internal/types"
	"testing"
)

func TestAnswerRelatedExplicitNativeFileFenceNarrowsWholeLibrary(t *testing.T) {
	ctx := withMultiKBEvidence(t.Context(), "u", "s", "a", types.SearchTargets{{TenantID: 1, KnowledgeBaseID: "A", Type: types.SearchTargetTypeKnowledgeBase}, {TenantID: 1, KnowledgeBaseID: "B", Type: types.SearchTargetTypeKnowledge, KnowledgeIDs: []string{"allowed-b"}}})
	ctx = WithRelatedDocumentFence(ctx, []string{"a", "not-allowed-b"})
	g, _ := relatedGrants(ctx, ctx.Value(multiEvidenceKey{}).(*multiEvidence), 1)
	if !relatedAllowed(g, RelatedAnchor{"A", "a", "v"}) || relatedAllowed(g, RelatedAnchor{"A", "sibling", "v"}) || relatedAllowed(g, RelatedAnchor{"B", "not-allowed-b", "v"}) || relatedAllowed(g, RelatedAnchor{"B", "allowed-b", "v"}) {
		t.Fatal(g)
	}
}

func TestAnswerRelatedProjectOrInterruptedTargetDoesNotSilentlySupplyBody(t *testing.T) {
	a := RelatedAnchor{"A", "a", "va"}
	b := RelatedAnchor{"B", "b", "vb"}
	for _, tc := range []struct {
		kind, behavior string
		wantBlocking   bool
	}{{"supplement", "project", true}, {"context", "project", false}, {"supplement", "timeout", false}, {"context", "revoked", false}} {
		ctx := withMultiKBEvidence(t.Context(), "u", "s", "attempt", types.SearchTargets{{TenantID: 1, KnowledgeBaseID: "A", Type: types.SearchTargetTypeKnowledgeBase}, {TenantID: 1, KnowledgeBaseID: "B", Type: types.SearchTargetTypeKnowledgeBase}})
		calls := 0
		list := func(_ context.Context, _ uint64, _ RelatedAnchor, _ []relatedGrant) (relatedList, error) {
			calls++
			if calls > 1 && tc.behavior == "revoked" {
				return relatedList{}, nil
			}
			return relatedList{Targets: []relatedTarget{{Target: b, Kind: tc.kind}}}, nil
		}
		read := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
			if tc.behavior == "timeout" {
				return nil, false, context.DeadlineExceeded
			}
			return []*types.SearchResult{{ID: "ch", KnowledgeID: "b", KnowledgeBaseID: "B", Content: "must not escape", ChunkType: "text"}}, false, nil
		}
		check := func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error) {
			state := "checked_no_match"
			if tc.behavior == "project" {
				state = "project_required"
			}
			return EvidenceSliceResult{Status: state, Versions: map[string]string{"b": "vb"}}, nil
		}
		out := exploreRelated(ctx, []RelatedHit{{a, "native"}}, "q", "q", read, list, check)
		if len(out.Sources) > 0 || out.ProjectRequired != tc.wantBlocking || out.Status == "checked" || out.Status == "none" {
			t.Fatal(tc, out)
		}
	}
}

func TestAnswerRelatedDoesNotWidenDocumentGrantsOrFollowStaleVersion(t *testing.T) {
	a := RelatedAnchor{"A", "a", "a1"}
	b := RelatedAnchor{"B", "b", "b1"}
	other := RelatedAnchor{"B", "other", "o1"}
	ctx := withMultiKBEvidence(context.Background(), "owner", "s", "attempt", types.SearchTargets{
		{TenantID: 1, KnowledgeBaseID: "A", Type: types.SearchTargetTypeKnowledgeBase}, {TenantID: 1, KnowledgeBaseID: "B", Type: types.SearchTargetTypeKnowledge, KnowledgeIDs: []string{"b"}}})
	for _, valid := range []bool{false, true} {
		reads := 0
		calls := 0
		list := func(_ context.Context, _ uint64, _ RelatedAnchor, _ []relatedGrant) (relatedList, error) {
			calls++
			return relatedList{Targets: []relatedTarget{{Target: other, Kind: "context"}, {Target: b, Kind: "supplement"}}}, nil
		}
		read := func(ctx context.Context, tnt uint64, kb, doc, pin string) ([]*types.SearchResult, bool, error) {
			reads++
			if doc != "b" || kb != "B" {
				t.Fatal(doc, kb)
			}
			return []*types.SearchResult{{ID: "c", KnowledgeID: "b", KnowledgeBaseID: "B", Content: "checked body", ChunkType: "text"}}, false, nil
		}
		check := func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error) {
			v := "stale"
			if valid {
				v = "b1"
			}
			return EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"b": v}}, nil
		}
		got := exploreRelated(ctx, []RelatedHit{{a, "native"}}, "q", "q", read, list, check)
		if reads != 1 || (len(got.Sources) == 1) != valid {
			t.Fatalf("valid=%t reads=%d result=%+v", valid, reads, got)
		}
		if valid && (calls != 2 || got.Sources[0].Kind != "supplement") {
			t.Fatal(calls, got)
		}
	}
}
