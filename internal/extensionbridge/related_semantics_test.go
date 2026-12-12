package extensionbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestRelatedSemanticsNegotiatedOnlyForRelatedReads(t *testing.T) {
	old := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = old })
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", strings.Repeat("m", 32))
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("g", 32))
	input := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a"}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "b"}}
	ctx := withMultiKBEvidence(t.Context(), "user", "session", "run", input)
	for _, mode := range []string{"legacy", "cross-kb", "template_for", "implements", "future-kind", "unknown-field"} {
		t.Run(mode, func(t *testing.T) {
			peerKB := "a"
			if mode == "legacy" || mode == "cross-kb" {
				peerKB = "b"
			}
			lists, reads, checks := 0, 0, 0
			sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(req *http.Request) (*http.Response, error) {
				var q sourceRequest
				dec := json.NewDecoder(req.Body)
				dec.DisallowUnknownFields()
				if dec.Decode(&q) != nil {
					t.Fatal("changed request shape")
				}
				var data any
				switch req.URL.Path {
				case relatedPath:
					lists++
					if req.Header.Get("X-LanRAG-Relation-Semantics") != "1" {
						t.Error("relation capability missing")
					}
					v := map[string]any{"target": RelatedAnchor{peerKB, "policy", "v2"}, "kind": "context"}
					if mode != "legacy" {
						v["kind"] = mode
						v["direction"] = "incoming"
						v["relation_id"] = "rid"
						v["revision"] = 2
					}
					if mode == "cross-kb" {
						v["kind"] = "implements"
					}
					if mode == "unknown-field" {
						v["kind"] = "template_for"
						v["extra"] = "invalid"
					}
					data = map[string]any{"targets": []any{v}, "truncated": false}
				case evidenceSlicePath:
					checks++
					if req.Header.Get("X-LanRAG-Relation-Semantics") != "" {
						t.Error("unexpected opt-in outside relation path")
					}
					data = map[string]any{"versions": map[string]string{"policy": "v2"}, "status": "checked_no_match"}
				default:
					t.Fatal(req.URL.Path)
				}
				body, _ := json.Marshal(map[string]any{"scope": q.Scope, "request_id": q.RequestID, "success": true, "data": data})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}
			read := func(ctx context.Context, tenant uint64, kb, doc, pin string) ([]*types.SearchResult, bool, error) {
				reads++
				if tenant != 7 || kb != peerKB || doc != "policy" {
					t.Fatal(tenant, kb, doc)
				}
				return []*types.SearchResult{{ID: "verified", KnowledgeBaseID: kb, KnowledgeID: doc, ChunkType: "text", Content: "only this body"}}, false, nil
			}
			x := ExploreCurrentRelations(ctx, []RelatedHit{{RelatedAnchor{"a", "main", "v1"}, "main-hit"}}, "query", "question", read)
			if mode == "unknown-field" || mode == "future-kind" || mode == "cross-kb" {
				if reads != 0 || checks != 0 || len(x.Sources) != 0 || len(x.Hints) != 0 {
					t.Fatalf("unknown target supplied facts: %+v", x)
				}
			} else if x.Status != "checked" || lists != 2 || checks != 1 || reads != 1 || len(x.Sources) != 1 {
				t.Fatalf("missing verified target: %+v lists=%d checks=%d reads=%d", x, lists, checks, reads)
			}
		})
	}
}

// Never replace the exact named clause with the document's first paragraph.
func TestRelatedSemanticsClausePinsAndRecheck(t *testing.T) {
	a, b := RelatedAnchor{"A", "rule", "v1"}, RelatedAnchor{"A", "notice", "v2"}
	for _, mode := range []string{"exception", "pending", "resolved", "other-anchor", "wrong-body", "moved", "mutated", "forbidden", "bad-resolution", "absent-note", "bad-direction", "duplicate-hit", "two-clauses", "same-clause", "exhausted", "json-budget", "other-native-chunk"} {
		t.Run(mode, func(t *testing.T) {
			ctx := withMultiKBEvidence(t.Context(), "u", "s", "r", types.SearchTargets{{TenantID: 7, KnowledgeBaseID: "A", Type: types.SearchTargetTypeKnowledgeBase}})
			if mode == "forbidden" {
				ctx = WithRelatedDocumentFence(ctx, []string{"rule"})
			}
			hit := []RelatedHit{{a, "first"}, {a, "ac"}}
			sem := RelationSemantics{RelationID: "rel", Revision: 2, Direction: "incoming", AnchorChunkID: "ac", TargetChunkID: "bc", AppliesWhen: "after hours"}
			target := relatedTarget{Target: b, Kind: "exception_to", RelationSemantics: sem}
			switch mode {
			case "pending":
				target.Kind = "conflicts_with"
			case "resolved", "bad-resolution", "absent-note":
				target.Kind = "conflicts_with"
				target.Resolution = "prefer_source"
				target.DecisionNote = "use notice"
				if mode == "absent-note" {
					target.DecisionNote = ""
				}
				if mode == "bad-resolution" {
					target.Resolution = "draft"
				}
			case "other-anchor":
				target.AnchorChunkID = "unmatched"
			case "bad-direction":
				target.Direction = "both"
			case "duplicate-hit":
				hit = append(hit, RelatedHit{b, "bc"})
			case "other-native-chunk":
				hit = append(hit, RelatedHit{b, "unrelated"})
			case "json-budget":
				target.AppliesWhen = strings.Repeat("<", 3700)
			}
			lists, reads, checks := 0, 0, 0
			list := func(_ context.Context, _ uint64, anchor RelatedAnchor, g []relatedGrant) (relatedList, error) {
				if anchor != a {
					return relatedList{}, nil
				}
				lists++
				t1 := target
				if lists > 1 && mode == "mutated" {
					t1.Revision++
				}
				ts := []relatedTarget{t1}
				switch mode {
				case "same-clause", "two-clauses", "exhausted":
					n := 2
					if mode == "exhausted" {
						n = 4
					}
					for i := 1; i < n; i++ {
						next := target
						next.RelationID += string(rune('a' + i))
						if mode != "same-clause" {
							next.TargetChunkID += string(rune('a' + i))
						}
						ts = append(ts, next)
					}
				}
				return relatedList{Targets: ts}, nil
			}
			read := func(_ context.Context, _ uint64, kb, doc, pin string) ([]*types.SearchResult, bool, error) {
				reads++
				if !strings.HasPrefix(pin, "bc") {
					t.Fatalf("missing targeted read: %q", pin)
				}
				if mode == "wrong-body" {
					pin = "page-one"
				}
				return []*types.SearchResult{{ID: pin, KnowledgeBaseID: kb, KnowledgeID: doc, ChunkType: "text", Content: "read: " + pin}}, false, nil
			}
			check := func(_ context.Context, _ string, in []SourceInput, _, _ string) (EvidenceSliceResult, error) {
				checks++
				if len(in) != 2 || in[0].ValueHash != SourceFieldHash("read: "+in[0].ChunkID) {
					t.Fatalf("unverified support: %+v", in)
				}
				v := "v2"
				if mode == "moved" {
					v = "v3"
				}
				return EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"notice": v}}, nil
			}
			got := exploreRelated(ctx, hit, "q", "q", read, list, check)
			switch mode {
			case "exception", "pending", "resolved", "other-native-chunk":
				if lists != 2 || reads != 1 || checks != 1 || len(got.Sources) != 1 || len(got.Hints) != 1 || got.Status != "checked" {
					t.Fatalf("expected both endpoint checks, got %+v %d %d %d", got, lists, reads, checks)
				}
				h := got.Hints[0]
				if h.Source.ChunkID != "bc" || h.Target.ChunkID != "ac" || h.Kind != target.Kind || h.Resolution != target.Resolution || h.DecisionNote != target.DecisionNote || h.AppliesWhen != target.AppliesWhen {
					t.Fatalf("misbound hint %+v", h)
				}
			case "two-clauses", "same-clause":
				want := 2
				if mode == "same-clause" {
					want = 1
				}
				if reads != want || checks != want || len(got.Sources) != want || len(got.Hints) != 2 || got.Status != "checked" {
					t.Fatalf("lost or duplicated clauses: %+v", got)
				}
			case "exhausted":
				if len(got.Hints) != 3 || got.Status != "partial" || reads != 3 {
					t.Fatalf("false complete or over budget %+v", got)
				}
			case "duplicate-hit":
				if len(got.Hints) != 1 || got.Status != "checked" || reads+checks != 0 || lists != 2 || len(got.Sources) != 0 {
					t.Fatalf("native pair lost or duplicated: %+v", got)
				}
			default:
				if len(got.Sources) != 0 || len(got.Hints) != 0 || got.Status == "checked" {
					t.Fatalf("stale data escaped: %+v", got)
				}
				if mode != "wrong-body" && mode != "moved" && mode != "mutated" && reads != 0 {
					t.Fatalf("unexpected read, mode=%s", mode)
				}
			}
		})
	}
}

type pinnedChunkRepo struct {
	relatedChunkReader
	got   string
	chunk *types.Chunk
}

func (r *pinnedChunkRepo) GetChunkByID(_ context.Context, t uint64, id string) (*types.Chunk, error) {
	r.got = id
	return r.chunk, nil
}

func TestRelatedSemanticsPinnedChunkReadOwnsItsDocument(t *testing.T) {
	old := EvaluateDocuments
	t.Cleanup(func() { EvaluateDocuments = old })
	allowed := true
	EvaluateDocuments = func(_ context.Context, tenant uint64, kbs, docs []string) (map[string]bool, error) {
		if tenant != 7 || len(kbs) != 1 || kbs[0] != "A" || len(docs) != 1 || docs[0] != "parent" {
			t.Fatal("wrong native grant")
		}
		return map[string]bool{"parent": allowed}, nil
	}
	repo := &pinnedChunkRepo{}
	read := NewRelatedBodyReader(repo, func(_ context.Context, tnt uint64, doc string) (*types.Knowledge, error) {
		return &types.Knowledge{ID: doc, TenantID: tnt, KnowledgeBaseID: "A", EnableStatus: "enabled", ParseStatus: types.ParseStatusCompleted, Title: "policy"}, nil
	})
	for _, mode := range []string{"exact", "foreign-doc", "foreign-kb", "foreign-tenant", "wrong-id", "disabled", "pending", "revoked"} {
		allowed = mode != "revoked"
		repo.got = ""
		c := &types.Chunk{ID: "later", TenantID: 7, KnowledgeBaseID: "A", KnowledgeID: "parent", Content: "pinned section", ChunkIndex: 37, ChunkType: types.ChunkTypeText, IsEnabled: true, IndexStatus: "ready"}
		switch mode {
		case "foreign-doc":
			c.KnowledgeID = "other"
		case "foreign-kb":
			c.KnowledgeBaseID = "B"
		case "foreign-tenant":
			c.TenantID = 9
		case "wrong-id":
			c.ID = "prefix"
		case "disabled":
			c.IsEnabled = false
		case "pending":
			c.IndexStatus = "pending"
		}
		repo.chunk = c
		rs, more, err := read(t.Context(), 7, "A", "parent", "later")
		if mode == "exact" {
			if err != nil || more || len(rs) != 1 || rs[0].Content != "pinned section" || rs[0].ChunkIndex != 37 || repo.got != "later" {
				t.Fatalf("pin not read: %v %v", rs, err)
			}
		} else if err == nil || len(rs) != 0 || !allowed && repo.got != "" {
			t.Fatalf("unexpected pin read for %s", mode)
		}
	}
}
