package extensionbridge

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestAnswerRoleFencedDiscoveryAndNoOverride(t *testing.T) {
	for _, kind := range []string{"amends", "interprets", "cites", "explains_more", "reading_note", "related_to"} {
		t.Run(kind, func(t *testing.T) {
			a, b := RelatedAnchor{"kb", "main", "v-a"}, RelatedAnchor{"kb", "other", "v-b"}
			ctx := withMultiKBEvidence(t.Context(), "u", "s", "r", types.SearchTargets{{TenantID: 7, KnowledgeBaseID: "kb", Type: types.SearchTargetTypeKnowledgeBase}})
			list := func(_ context.Context, _ uint64, x RelatedAnchor, g []relatedGrant) (relatedList, error) {
				if x != a {
					return relatedList{}, nil
				}
				return relatedList{Targets: []relatedTarget{{Target: b, Kind: kind, RelationSemantics: RelationSemantics{RelationID: "rid", Revision: 1, Direction: "incoming"}}}}, nil
			}
			read := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
				t.Fatal("additional read not allowed")
				return nil, false, nil
			}
			hits := []RelatedHit{{a, "chunk-a"}, {b, "chunk-b"}}
			if kind != "amends" && kind != "interprets" {
				x := exploreRelated(ctx, hits[:1], "q", "q", read, list, nil)
				if len(x.Hints) > 0 || len(x.Sources) > 0 {
					t.Fatal("discovery escaped top-k", x)
				}
			}
			x := exploreRelated(ctx, hits, "q", "q", read, list, nil)
			if kind == "related_to" {
				if len(x.Hints) > 0 {
					t.Fatal("similarity has no evidentiary weight")
				}
				return
			}
			if len(x.Hints) != 1 || x.Hints[0].Source != hits[1] || x.Hints[0].Target != hits[0] || x.Hints[0].Kind != kind {
				t.Fatalf("lost or flipped role: %+v", x)
			}
			if y := exploreRelated(WithRelatedDocumentFence(ctx, []string{"main"}), hits, "q", "q", read, list, nil); len(y.Hints) != 0 {
				t.Fatal("escaped rights", y)
			}
		})
	}
}

func TestAnswerSourceRoleNeverGrantsArchiveOrAnotherFile(t *testing.T) {
	a := RelatedAnchor{"kb", "selected", "v"}
	hit := RelatedHit{a, "chunk"}
	ctx := withMultiKBEvidence(t.Context(), "u", "s", "r", types.SearchTargets{{TenantID: 7, KnowledgeBaseID: "kb", Type: types.SearchTargetTypeKnowledgeBase}})
	read := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
		t.Fatal("must not ask for peer contents")
		return nil, false, nil
	}
	for _, mode := range []string{"valid", "fenced", "retracted", "unrecognized", "cancelled", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			if mode == "fenced" {
				ctx = WithRelatedDocumentFence(ctx, []string{"selected"})
			}
			calls := 0
			list := func(_ context.Context, _ uint64, v RelatedAnchor, g []relatedGrant) (relatedList, error) {
				calls++
				if v != a {
					t.Fatal("new anchor")
				}
				if calls > 1 && mode == "retracted" {
					return relatedList{}, nil
				}
				if mode == "cancelled" {
					cancel()
				}
				raw := `{"source_roles":[{"kind":"split_from","status":"published"}]}`
				if mode == "unrecognized" {
					raw = `{"source_roles":[{"kind":"merged_into","status":"published"}]}`
				}
				if mode == "duplicate" {
					raw = `{"source_roles":[{"kind":"split_from","status":"published"},{"kind":"split_from","status":"published"}]}`
				}
				var got relatedList
				if e := json.Unmarshal([]byte(raw), &got); e != nil {
					t.Fatal(e)
				}
				return got, nil
			}
			x := exploreRelated(ctx, []RelatedHit{hit}, "q", "q", read, list, nil)
			if len(x.Sources) != 0 {
				t.Fatal(x)
			}
			if mode == "valid" || mode == "duplicate" {
				if calls != 2 || len(x.Hints) != 1 || x.Hints[0].Source != hit || x.Hints[0].Kind != "split_from" || x.Hints[0].Target != (RelatedHit{}) {
					t.Fatal(calls, x)
				}
			} else if len(x.Hints) != 0 {
				t.Fatal(x)
			}
		})
	}
}

func TestAnswerRoleHighPriorityReadRechecksTheSameScopeAndDocument(t *testing.T) {
	for _, kind := range []string{"amends", "interprets", "repeals"} {
		for _, mode := range []string{"ok", "forbidden", "moved", "drift", "wrong-clock"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				a, b := RelatedAnchor{"kb", "main", "v1"}, RelatedAnchor{"kb2", "peer", "v2"}
				if kind == "repeals" {
					b.KnowledgeBaseID = "kb"
				}
				ctx := withMultiKBEvidence(t.Context(), "u", "s", "r", types.SearchTargets{{TenantID: 7, KnowledgeBaseID: "kb", Type: types.SearchTargetTypeKnowledgeBase}, {TenantID: 7, KnowledgeBaseID: "kb2", Type: types.SearchTargetTypeKnowledgeBase}})
				if mode == "forbidden" {
					ctx = WithRelatedDocumentFence(ctx, []string{"main"})
				}
				target := relatedTarget{Target: b, Kind: kind, RelationSemantics: RelationSemantics{RelationID: "rel", Direction: "incoming", Revision: 1}}
				if kind == "repeals" {
					target.Revision = 2
					target.EffectiveAtMS = time.Now().Add(time.Hour).UnixMilli()
				}
				if mode == "wrong-clock" {
					target.EffectiveAtMS = time.Now().Add(-time.Hour).UnixMilli()
				}
				lists, reads := 0, 0
				list := func(_ context.Context, _ uint64, v RelatedAnchor, _ []relatedGrant) (relatedList, error) {
					lists++
					if v != a {
						t.Fatal("second hop")
					}
					if lists == 2 && mode == "moved" {
						target.Revision++
					}
					return relatedList{Targets: []relatedTarget{target}}, nil
				}
				read := func(_ context.Context, tenant uint64, kb, d, pin string) ([]*types.SearchResult, bool, error) {
					reads++
					if tenant != 7 || kb != b.KnowledgeBaseID || d != b.DocumentID || pin != "" {
						t.Fatal(tenant, kb, d, pin)
					}
					return []*types.SearchResult{{ID: "p", KnowledgeBaseID: kb, KnowledgeID: d, ChunkType: "text", Content: "pinned text"}}, false, nil
				}
				verify := func(_ context.Context, kb string, inputs []SourceInput, _, _ string) (EvidenceSliceResult, error) {
					if kb != b.KnowledgeBaseID || len(inputs) != 2 || inputs[0].ValueHash != SourceFieldHash("pinned text") {
						t.Fatal(kb, inputs)
					}
					v := b.VersionID
					if mode == "drift" {
						v = "v3"
					}
					return EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{b.DocumentID: v}}, nil
				}
				x := exploreRelated(ctx, []RelatedHit{{a, "a"}}, "q", "q", read, list, verify)
				if mode == "ok" {
					if len(x.Hints) != 1 || len(x.Sources) != 1 || x.Hints[0].Source.RelatedAnchor != b || x.Hints[0].Target.RelatedAnchor != a || lists != 2 || reads != 1 {
						t.Fatal(x, lists, reads)
					}
				} else if len(x.Hints) != 0 || len(x.Sources) != 0 || ((mode == "forbidden" || mode == "wrong-clock") && reads != 0) {
					t.Fatal(x, lists, reads)
				}
			})
		}
	}
}
