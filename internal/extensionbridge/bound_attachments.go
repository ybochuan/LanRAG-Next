package extensionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

type checklistCardsKey struct{}

func WithChecklistCards(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, checklistCardsKey{}, true)
}

type BoundAttachmentState string

const (
	BoundAttachmentsNone        BoundAttachmentState = "none"
	BoundAttachmentsComplete    BoundAttachmentState = "complete"
	BoundAttachmentsPartial     BoundAttachmentState = "partial"
	BoundAttachmentsUnavailable BoundAttachmentState = "unavailable"
)

type boundPinsRequest struct {
	RequestID string            `json:"request_id"`
	Tenant    uint64            `json:"tenant_id"`
	KB        string            `json:"knowledge_base_id"`
	Versions  map[string]string `json:"versions"`
}
type boundPinsResponse struct {
	RequestID string                         `json:"request_id"`
	Tenant    uint64                         `json:"tenant_id"`
	KBs       []string                       `json:"knowledge_base_ids"`
	Links     map[string][]RelatedAttachment `json:"related_attachments"`
	Partial   bool                           `json:"partial"`
}

func fetchBoundCards(ctx context.Context, q boundPinsRequest) (out boundPinsResponse, err error) {
	key := os.Getenv("AGENTRAG_MANAGEMENT_KEY")
	if len(key) < 32 {
		return out, ErrUnattributed
	}
	b, err := json.Marshal(q)
	if err != nil {
		return out, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8090/bridge/bound-attachment-cards", bytes.NewReader(b))
	if err != nil {
		return out, err
	}
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-AgentRAG-Bridge-Version", "1")
	c := *bridgeHTTPClient
	c.Timeout = time.Second
	res, err := c.Do(r)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return out, ErrUnattributed
	}
	b, err = io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(b) > 1<<20 || json.Unmarshal(b, &out) != nil {
		return boundPinsResponse{}, ErrUnattributed
	}
	return
}

// Both retrieval scopes use the same download ACL and the Host's current
// ownership, lifecycle, parent/child hash and version checks.
func checkedBoundCards(ctx context.Context, q boundPinsRequest, fetch func(context.Context, boundPinsRequest) (boundPinsResponse, error)) (boundPinsResponse, bool) {
	kb := q.KB
	// The download route requires Contributor plus Editor KB access. A read grant
	// through a shared agent, even on a readable knowledge base, isn't sufficient.
	caller := types.CallerFromContext(ctx)
	if caller.TenantID == 0 || !caller.Role.HasPermission(types.TenantRoleContributor) || types.AuthorizeTenantAPIKeyKnowledgeBases(ctx, kb) != nil ||
		(caller.TenantID != q.Tenant && !access.HasKBGrant(ctx, kb, q.Tenant, types.OrgRoleEditor)) {
		return boundPinsResponse{}, false
	}
	if k, ok := types.TenantAPIKeyScopeFromContext(ctx); ok && !k.HasCapability(types.APIKeyCapabilityRetrieve) {
		return boundPinsResponse{}, false
	}
	if len(q.Versions) == 0 || len(q.Versions) > 32 {
		return boundPinsResponse{}, false
	}
	res, err := fetch(ctx, q)
	if err != nil || ctx.Err() != nil || res.RequestID != q.RequestID || res.Tenant != q.Tenant || !slices.Equal(res.KBs, []string{kb}) {
		return boundPinsResponse{}, false
	}
	for parent, items := range res.Links {
		if _, ok := q.Versions[parent]; !ok || len(items) > 32 {
			return boundPinsResponse{}, false
		}
		for _, a := range items {
			if a.KnowledgeBaseID != kb || a.ParentDocumentID != parent || !sourceID(a.KnowledgeID) || a.KnowledgeID == parent || a.FileName == "" || a.DownloadURL != "/api/v1/knowledge/"+url.PathEscape(a.KnowledgeID)+"/download" {
				return boundPinsResponse{}, false
			}
		}
	}
	return res, true
}

// EnrichBoundAnswerAttachments only attaches download metadata to already checked
// rows; it never expands the selected search scope or adds answer evidence.
func EnrichBoundAnswerAttachments(ctx context.Context, kb string, versions map[string]string, refs []*types.SearchResult, targets types.SearchTargets) BoundAttachmentState {
	return enrichBoundCards(ctx, kb, versions, refs, targets, fetchBoundCards)
}
func enrichBoundCards(ctx context.Context, kb string, versions map[string]string, refs []*types.SearchResult, targets types.SearchTargets, fetch func(context.Context, boundPinsRequest) (boundPinsResponse, error)) BoundAttachmentState {
	for _, r := range refs {
		if r != nil {
			delete(r.Metadata, "related_attachments")
		}
	}
	m, _ := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if m == nil {
		return BoundAttachmentsUnavailable
	}
	g := m.grants[kb]
	if g == nil || g.conflict {
		return BoundAttachmentsUnavailable
	}
	inherit := map[string]bool{}
	whole := false
	for _, t := range targets {
		if t == nil || t.KnowledgeBaseID != kb || len(t.TagIDs) > 0 || len(t.ScopeTagIDs) > 0 {
			continue
		}
		if t.Type == types.SearchTargetTypeKnowledgeBase && len(t.KnowledgeIDs) == 0 {
			whole = true
		}
		if t.Type == types.SearchTargetTypeKnowledge {
			for _, d := range t.KnowledgeIDs {
				inherit[d] = true
			}
		}
	}
	q := boundPinsRequest{uuid.NewString(), g.tenant, kb, map[string]string{}}
	for _, r := range refs {
		if r != nil && r.KnowledgeBaseID == kb && sourceID(r.KnowledgeID) && sourceID(versions[r.KnowledgeID]) && (g.whole || g.docs[r.KnowledgeID]) {
			q.Versions[r.KnowledgeID] = versions[r.KnowledgeID]
		}
	}
	res, ok := checkedBoundCards(ctx, q, fetch)
	if !ok {
		return BoundAttachmentsUnavailable
	}
	kept := map[string]string{}
	checklist, _ := ctx.Value(checklistCardsKey{}).(bool)
	filtered := false
	partial := res.Partial
	for _, items := range res.Links {
		if len(items) >= 32 {
			partial = true
			break
		}
	}
	for parent, items := range res.Links {
		var valid []RelatedAttachment
		for _, a := range items {
			if checklist && (a.MappingStatus != "confirmed" && a.MappingStatus != "manual" || !whole || !g.whole || partial) {
				filtered = true
				continue
			}
			if (whole && g.whole) || inherit[parent] && (g.whole || g.docs[parent]) || g.docs[a.KnowledgeID] {
				valid = append(valid, a)
			}
		}
		// Never infer uniqueness from a partial/truncated set that the client would
		// mistake for complete. Complete sets retain confirmed number/title/excerpt.
		if len(valid) > 0 && (!partial || len(valid) == 32) {
			b, _ := json.Marshal(valid)
			kept[parent] = string(b)
		}
	}
	for _, r := range refs {
		if r != nil && r.KnowledgeBaseID == kb && kept[r.KnowledgeID] != "" {
			if r.Metadata == nil {
				r.Metadata = map[string]string{}
			}
			r.Metadata["related_attachments"] = kept[r.KnowledgeID]
		}
	}
	if partial || filtered {
		return BoundAttachmentsPartial
	}
	if len(kept) == 0 {
		return BoundAttachmentsNone
	}
	return BoundAttachmentsComplete
}

const BoundAttachmentBudget = 1500 * time.Millisecond

// OrderedAttachmentKBs preserves native ranking under the shared enrichment deadline.
func OrderedAttachmentKBs(refs []*types.SearchResult) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range refs {
		if r != nil && r.KnowledgeBaseID != "" && !seen[r.KnowledgeBaseID] {
			out = append(out, r.KnowledgeBaseID)
			seen[r.KnowledgeBaseID] = true
		}
	}
	return out
}
