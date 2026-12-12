package extensionbridge

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestBoundCardsAuthorizationAndParentOnly(t *testing.T) {
	for _, tt := range []struct {
		name                string
		role                types.TenantRole
		tenant              uint64
		tag, wrong, partial bool
		want                BoundAttachmentState
	}{
		{"explicit parent", types.TenantRoleContributor, 7, false, false, false, BoundAttachmentsComplete}, {"restricted tags", types.TenantRoleContributor, 7, true, false, false, BoundAttachmentsNone},
		{"read only role", types.TenantRoleViewer, 7, false, false, false, BoundAttachmentsUnavailable}, {"readable other tenant is not editor", types.TenantRoleOwner, 8, false, false, false, BoundAttachmentsUnavailable},
		{"foreign result", types.TenantRoleContributor, 7, false, true, false, BoundAttachmentsUnavailable}, {"incomplete lookup", types.TenantRoleContributor, 7, false, false, true, BoundAttachmentsPartial},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, KnowledgeIDs: []string{"p"}, TenantID: 7, KnowledgeBaseID: "a"}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "b"}}
			if tt.tag {
				ts[0].ScopeTagIDs = []string{"filtered"}
			}
			ctx := types.WithCaller(t.Context(), types.Caller{UserID: "u", TenantID: tt.tenant, Role: tt.role})
			ctx = withMultiKBEvidence(ctx, "u", "s", "x", ts)
			r := &types.SearchResult{KnowledgeBaseID: "a", KnowledgeID: "p", Metadata: map[string]string{"related_attachments": "stale"}}
			called := false
			state := enrichBoundCards(ctx, "a", map[string]string{"p": "vp"}, []*types.SearchResult{r}, ts, func(_ context.Context, q boundPinsRequest) (boundPinsResponse, error) {
				called = true
				if len(q.Versions) != 1 || q.Versions["p"] != "vp" || q.Tenant != 7 {
					t.Fatal(q)
				}
				a := RelatedAttachment{KnowledgeID: "a1", KnowledgeBaseID: "a", ParentDocumentID: "p", FileName: "a.txt", DownloadURL: "/api/v1/knowledge/a1/download", MappingStatus: "manual", AttachmentSequence: 1}
				if tt.wrong {
					a.KnowledgeBaseID = "b"
				}
				return boundPinsResponse{q.RequestID, q.Tenant, []string{"a"}, map[string][]RelatedAttachment{"p": {a}}, tt.partial}, nil
			})
			if state != tt.want {
				t.Fatal(state)
			}
			if state == BoundAttachmentsComplete {
				if !strings.Contains(r.Metadata["related_attachments"], "manual") {
					t.Fatal(r.Metadata)
				}
			} else if r.Metadata["related_attachments"] != "" {
				t.Fatal(r.Metadata)
			}
			if (tt.role == types.TenantRoleViewer || tt.tenant != 7) && called {
				t.Fatal("looked up files outside download authority")
			}
		})
	}
}

func TestBoundCardsNoFalseUniqueFromOtherTruncatedParent(t *testing.T) {
	ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a"}}
	ctx := withMultiKBEvidence(types.WithCaller(t.Context(), types.Caller{TenantID: 7, Role: types.TenantRoleContributor}), "u", "s", "x", ts)
	refs := []*types.SearchResult{{KnowledgeBaseID: "a", KnowledgeID: "p"}, {KnowledgeBaseID: "a", KnowledgeID: "q"}}
	mk := func(p, id string) RelatedAttachment {
		return RelatedAttachment{KnowledgeID: id, KnowledgeBaseID: "a", ParentDocumentID: p, FileName: id + ".txt", DownloadURL: "/api/v1/knowledge/" + id + "/download"}
	}
	state := enrichBoundCards(ctx, "a", map[string]string{"p": "vp", "q": "vq"}, refs, ts, func(_ context.Context, q boundPinsRequest) (boundPinsResponse, error) {
		many := make([]RelatedAttachment, 32)
		for i := range many {
			many[i] = mk("q", fmt.Sprintf("c%d", i))
		}
		return boundPinsResponse{q.RequestID, q.Tenant, []string{"a"}, map[string][]RelatedAttachment{"p": {mk("p", "a1")}, "q": many}, false}, nil
	})
	if state != BoundAttachmentsPartial || refs[0].Metadata["related_attachments"] != "" || refs[1].Metadata["related_attachments"] == "" {
		t.Fatalf("%s %#v", state, refs)
	}
}

func TestChecklistCardsOnlyConfirmedAndInScope(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a"}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "b"}}
		if explicit {
			ts[0].Type = types.SearchTargetTypeKnowledge
			ts[0].KnowledgeIDs = []string{"p"}
		}
		ctx := types.WithCaller(t.Context(), types.Caller{UserID: "u", TenantID: 7, Role: types.TenantRoleContributor})
		ctx = WithChecklistCards(withMultiKBEvidence(ctx, "u", "s", "x", ts), true)
		r := &types.SearchResult{KnowledgeBaseID: "a", KnowledgeID: "p", Metadata: map[string]string{"related_attachments": "stale"}}
		state := enrichBoundCards(ctx, "a", map[string]string{"p": "vp"}, []*types.SearchResult{r}, ts, func(_ context.Context, q boundPinsRequest) (boundPinsResponse, error) {
			var cards []RelatedAttachment
			for _, kind := range []string{"candidate", "confirmed", "manual"} {
				cards = append(cards, RelatedAttachment{KnowledgeID: kind, KnowledgeBaseID: "a", ParentDocumentID: "p", FileName: kind + ".pdf", DownloadURL: "/api/v1/knowledge/" + kind + "/download", MappingStatus: kind})
			}
			return boundPinsResponse{q.RequestID, 7, []string{"a"}, map[string][]RelatedAttachment{"p": cards}, false}, nil
		})
		got := r.Metadata["related_attachments"]
		if state != BoundAttachmentsPartial || strings.Contains(got, "candidate") || explicit && got != "" || !explicit && (!strings.Contains(got, "confirmed/download") || !strings.Contains(got, "manual/download")) {
			t.Fatal(state, got)
		}
	}
}
