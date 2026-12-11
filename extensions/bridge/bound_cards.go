package bridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
)

type boundCardsPolicy interface {
	BoundAttachmentCards(context.Context, uint64, string, map[string]string) (map[string][]contract.RelatedAttachment, error)
}

func (h *AttachmentHandler) serveBoundCards(w http.ResponseWriter, r *http.Request) {
	if h == nil || len(h.Key) < 32 {
		writeError(w, 503, "attachments_unavailable")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.Key)) != 1 {
		writeError(w, 401, "attachments_unauthorized")
		return
	}
	p, ok := h.Policy.(boundCardsPolicy)
	if !ok {
		writeError(w, 503, "attachments_unavailable")
		return
	}
	var q struct {
		RequestID string            `json:"request_id"`
		Tenant    uint64            `json:"tenant_id"`
		KB        string            `json:"knowledge_base_id"`
		Versions  map[string]string `json:"versions"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, contract.MaxRequestBytes))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || q.RequestID == "" || len(q.RequestID) > 128 {
		writeError(w, 400, "invalid_attachment_request")
		return
	}
	links, e := p.BoundAttachmentCards(r.Context(), q.Tenant, q.KB, q.Versions)
	if e != nil && !errors.Is(e, retrieval.ErrIncompleteBoundCards) {
		writeError(w, 503, "attachments_unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		contract.AfterRetrieveResponse
		Partial bool `json:"partial"`
	}{contract.AfterRetrieveResponse{RequestID: q.RequestID, TenantID: q.Tenant, KnowledgeBaseIDs: []string{q.KB}, RelatedAttachments: links}, e != nil})
}
