package bridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/ingest"
)

// IngestHandler accepts original terminal notifications from the local Core.
type IngestHandler struct {
	Key              string
	TenantID         uint64
	KnowledgeBaseIDs []string
	Events           *ingest.EventStore
	Reconcile        chan<- struct{} // Optional coalesced wake after a new committed event.
}

func (h *IngestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(h.Key) < 32 || h.Events == nil {
		writeError(w, http.StatusServiceUnavailable, "ingest_event_unavailable")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.Key)) != 1 {
		writeError(w, http.StatusUnauthorized, "ingest_event_unauthorized")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, contract.MaxRequestBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "ingest_event_too_large")
		return
	}
	event, decodeErr := contract.DecodeIngestEvent(body)
	if err != nil || decodeErr != nil {
		writeError(w, http.StatusBadRequest, "invalid_ingest_event")
		return
	}
	if event.TenantID != h.TenantID || !slices.Contains(h.KnowledgeBaseIDs, event.KnowledgeBaseID) {
		writeError(w, http.StatusForbidden, "ingest_scope_not_configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
	defer cancel()
	status, err := h.Events.Record(ctx, event)
	if errors.Is(err, ingest.ErrEventConflict) {
		writeError(w, http.StatusConflict, "ingest_event_conflict")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "ingest_event_unavailable")
		return
	}
	if status == ingest.EventAccepted {
		select {
		case h.Reconcile <- struct{}{}:
		default:
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Status string `json:"status"`
	}{status})
}
