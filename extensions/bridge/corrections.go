package bridge

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
)

const (
	correctionSourcesPerSecond   = 32
	correctionSourcesMaxInFlight = 4
)

// CorrectionSourcesHandler accepts only native calls in configured scopes.
type CorrectionSourcesHandler struct {
	Key                     string
	TenantID                uint64
	KnowledgeBaseIDs        []string
	EnabledKnowledgeBaseIDs []string
	Corrections             *corrections.Service

	mu         sync.Mutex
	window     time.Time
	started    int
	inFlight   int
	loggedDrop bool
}

func (h *CorrectionSourcesHandler) admit(now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if now.Sub(h.window) >= time.Second {
		h.window, h.started, h.loggedDrop = now, 0, false
	}
	if h.started >= correctionSourcesPerSecond || h.inFlight >= correctionSourcesMaxInFlight {
		if !h.loggedDrop {
			log.Printf("bridge_correction_sources_throttled admitted=%d in_flight=%d", h.started, h.inFlight)
			h.loggedDrop = true
		}
		return false
	}
	h.started++
	h.inFlight++
	return true
}

func (h *CorrectionSourcesHandler) release() {
	h.mu.Lock()
	h.inFlight--
	h.mu.Unlock()
}

func (h *CorrectionSourcesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || len(h.Key) < 32 || h.Corrections == nil {
		writeError(w, 503, "correction_sources_unavailable")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.Key)) != 1 {
		writeError(w, 401, "correction_sources_unauthorized")
		return
	}
	if !h.admit(time.Now()) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "correction_sources_throttled")
		return
	}
	defer h.release()
	var req struct {
		LookupVersion   int      `json:"lookup_version,omitempty"`
		ScopeMode       string   `json:"scope_mode,omitempty"`
		TenantID        uint64   `json:"tenant_id"`
		KnowledgeBaseID string   `json:"knowledge_base_id"`
		KnowledgeIDs    []string `json:"knowledge_ids"`
		Query           string   `json:"query"`
		Question        string   `json:"question,omitempty"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF || req.TenantID == 0 || !corrections.ValidID(req.KnowledgeBaseID) {
		writeError(w, 400, "invalid_correction_sources_request")
		return
	}
	if req.TenantID != h.TenantID || !slices.Contains(h.KnowledgeBaseIDs, req.KnowledgeBaseID) {
		writeError(w, 403, "correction_scope_not_configured")
		return
	}
	if req.LookupVersion == 2 {
		if req.ScopeMode != "documents" && req.ScopeMode != "whole" || req.ScopeMode == "whole" && len(req.KnowledgeIDs) != 0 {
			writeError(w, 400, "invalid_correction_sources_request")
			return
		}
		if h.EnabledKnowledgeBaseIDs != nil && !slices.Contains(h.EnabledKnowledgeBaseIDs, req.KnowledgeBaseID) {
			writeError(w, 503, "correction_sources_unavailable")
			return
		}
		scope := corrections.Scope{TenantID: req.TenantID, KnowledgeBaseID: req.KnowledgeBaseID}
		hits, partial, err := h.Corrections.DiscoverPins(r.Context(), scope, req.ScopeMode == "whole", req.KnowledgeIDs, req.Query, req.Question)
		if errors.Is(err, corrections.ErrInvalid) {
			writeError(w, 400, "invalid_correction_sources_request")
			return
		}
		if err != nil {
			writeError(w, 503, "correction_sources_unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			LookupVersion   int                           `json:"lookup_version"`
			TenantID        uint64                        `json:"tenant_id"`
			KnowledgeBaseID string                        `json:"knowledge_base_id"`
			Pins            []corrections.VersionedSource `json:"pins"`
			Partial         bool                          `json:"partial"`
		}{2, req.TenantID, req.KnowledgeBaseID, hits, partial})
		return
	}
	if req.LookupVersion != 0 || req.ScopeMode != "" {
		writeError(w, 400, "invalid_correction_sources_request")
		return
	}
	ids := req.KnowledgeIDs
	if h.EnabledKnowledgeBaseIDs != nil && !slices.Contains(h.EnabledKnowledgeBaseIDs, req.KnowledgeBaseID) {
		ids = nil
	}
	out, err := h.Corrections.SourcesForQuestion(r.Context(), corrections.Scope{TenantID: req.TenantID, KnowledgeBaseID: req.KnowledgeBaseID}, ids, req.Query, req.Question)
	if errors.Is(err, corrections.ErrInvalid) {
		writeError(w, 400, "invalid_correction_sources_request")
		return
	}
	if err != nil {
		writeError(w, 503, "correction_sources_unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Sources []corrections.Source `json:"sources"`
	}{out})
}
