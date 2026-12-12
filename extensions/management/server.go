// Package management adapts authenticated, scoped UI operations to extension services.
package management

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/attachmentworkbench"
	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/cleanup"
	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/ingest"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// Server serves only server-authorized scopes; its credential never reaches a browser.
type Server struct {
	db                     *store.DB
	key                    string
	scopes                 map[lifecycle.PolicyScope]bool
	sources                *lineage.Registry
	business               *business.Service
	corrections            *corrections.Service
	cleanup                *cleanup.Service
	attachments            *attachmentworkbench.Service
	renditions             *lineage.Renditions
	nativeDB               string
	titles                 func(context.Context, string, []string) (map[string]string, error)
	feedbackNotify         func(context.Context, uint64, string, string)
	tagHealth              TagHealth
	reconciliationProgress func(ingest.Scope) ingest.Progress
}

// WithNativeSQLite supplies the read-only join and its scoped API fallback.
func (s *Server) WithNativeSQLite(path string, titles func(context.Context, string, []string) (map[string]string, error)) *Server {
	s.nativeDB, s.titles = path, titles
	return s
}

// WithBusiness shares the worker's real source and native publisher adapters.
func (s *Server) WithBusiness(b *business.Service) *Server { s.business = b; return s }

// WithCleanup shares the worker's cleanup queue with workbench actions.
func (s *Server) WithCleanup(c *cleanup.Service) *Server { s.cleanup = c; return s }

// WithFeedbackNotifier wires the non-blocking review-notification path.
func (s *Server) WithFeedbackNotifier(fn func(context.Context, uint64, string, string)) *Server {
	s.feedbackNotify = fn
	return s
}

func (s *Server) WithAttachments(a *attachmentworkbench.Service) *Server { s.attachments = a; return s }

// WithTagHealth enables the read-only governance health summary.
func (s *Server) WithTagHealth(h TagHealth) *Server { s.tagHealth = h; return s }

// WithReconciliationProgress adds the selected scope's in-memory observation status.
func (s *Server) WithReconciliationProgress(read func(ingest.Scope) ingest.Progress) *Server {
	s.reconciliationProgress = read
	return s
}

// WithSources enables explicit declarations using the real native snapshot reader.
func (s *Server) WithSources(r *lineage.Registry) *Server { s.sources = r; return s }

// WithRenditions supplies the worker's scoped conversion binding and reader.
func (s *Server) WithRenditions(r *lineage.Renditions) *Server { s.renditions = r; return s }

// New creates a disabled (503) management adapter when no strong key is configured.
func New(db *store.DB, key string, scopes []lifecycle.PolicyScope) *Server {
	s := &Server{db: db, key: key, scopes: map[lifecycle.PolicyScope]bool{}, corrections: corrections.New(db, time.Now)}
	for _, v := range scopes {
		s.scopes[v] = true
	}
	return s
}

func (s *Server) relationKnowledgeBases(r Request) []string {
	// Older Core requests authorize only the root library.
	out := []string{r.KnowledgeBaseID}
	for _, kb := range r.ReadableKnowledgeBaseIDs {
		if kb != r.KnowledgeBaseID && s.scopes[lifecycle.PolicyScope{TenantID: r.TenantID, KnowledgeBaseID: kb}] {
			out = append(out, kb)
		}
	}
	return out
}

// Request carries authority supplied exclusively by the native facade.
type Request struct {
	Action                 string                `json:"action"`
	TenantID               uint64                `json:"tenant_id"`
	KnowledgeBaseID        string                `json:"knowledge_base_id"`
	DocumentID             string                `json:"document_id,omitempty"`
	VersionID              string                `json:"version_id,omitempty"`
	Query                  string                `json:"query,omitempty"`
	ApprovedFrom           string                `json:"approved_from,omitempty"`
	ApprovedTo             string                `json:"approved_to,omitempty"`
	ArtifactID             string                `json:"artifact_id,omitempty"`
	Page                   int                   `json:"page,omitempty"`
	PageSize               int                   `json:"page_size,omitempty"`
	State                  string                `json:"state,omitempty"`
	Title                  string                `json:"title,omitempty"`
	ListMode               string                `json:"list_mode,omitempty"`
	SortBy                 string                `json:"sort_by,omitempty"`
	SortOrder              string                `json:"sort_order,omitempty"`
	TagFilter              rawTagFilter          `json:"tag_filter,omitempty"`
	GraphMode              string                `json:"graph_mode,omitempty"`
	CanWrite               bool                  `json:"can_write"`
	ExpectedRevision       int64                 `json:"expected_revision"`
	Annotations            lifecycle.Annotations `json:"annotations"`
	Rules                  lifecycle.Rules       `json:"rules"`
	ActorID                string                `json:"actor_id,omitempty"`
	OperationID            string                `json:"operation_id,omitempty"`
	Parents                []string              `json:"parents,omitempty"`
	ParentKnowledgeBaseIDs []string              `json:"parent_knowledge_base_ids,omitempty"`
	Business               json.RawMessage       `json:"business,omitempty"`

	ReadableKnowledgeBaseIDs []string `json:"readable_knowledge_base_ids,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]string{"code": code, "message": code}})
}

// ServeHTTP rejects unsupported versions, unauthenticated callers and foreign scopes before DB access.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if s.db == nil || len(s.key) < 32 {
		writeError(w, 503, "management_not_configured")
		return
	}
	if r.Method != "POST" {
		writeError(w, 405, "method_not_allowed")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.key)) != 1 {
		writeError(w, 401, "unauthorized")
		return
	}
	if r.Header.Get("X-AgentRAG-Bridge-Version") != "1" {
		writeError(w, 400, "unsupported_version")
		return
	}
	if r.URL.Path == "/management/attachment-upload" {
		s.attachmentUpload(w, r)
		return
	}
	const maxFeedbackRequest = 192 << 10
	var req Request
	body := &io.LimitedReader{R: r.Body, N: maxFeedbackRequest + 1}
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF || body.N == 0 ||
		(req.Action != "qa_feedback_submit" && maxFeedbackRequest+1-body.N > 64<<10) {
		writeError(w, 400, "invalid_request")
		return
	}
	feedbackAction := req.Action == "qa_feedback_citation_choices" || req.Action == "qa_feedback_submit" || req.Action == "qa_feedback_list" || req.Action == "qa_feedback_review"
	configured := s.scopes[lifecycle.PolicyScope{TenantID: req.TenantID, KnowledgeBaseID: req.KnowledgeBaseID}]
	if feedbackAction {
		if !s.feedbackTenantConfigured(req.TenantID) || ((req.Action == "qa_feedback_list" || req.Action == "qa_feedback_review") && req.KnowledgeBaseID != "") || (req.Action == "qa_feedback_citation_choices" && !configured) {
			writeError(w, 403, "scope_not_configured")
			return
		}
		if !req.CanWrite && req.Action != "qa_feedback_citation_choices" && req.Action != "qa_feedback_submit" {
			writeError(w, 403, "read_only")
			return
		}
	} else if !configured {
		writeError(w, 403, "scope_not_configured")
		return
	}
	for _, kb := range req.ParentKnowledgeBaseIDs {
		if !s.scopes[lifecycle.PolicyScope{TenantID: req.TenantID, KnowledgeBaseID: kb}] {
			writeError(w, 403, "scope_not_configured")
			return
		}
	}
	if req.Action == "rendition_bind" || req.Action == "rendition_download" {
		s.serveRendition(w, r, req)
		return
	}
	mutation := req.Action == "put_annotations" || req.Action == "put_rules" || req.Action == "put_supplements" || req.Action == "retry_blocked" || strings.HasPrefix(req.Action, "business_") && !businessRead(req.Action)
	if mutation && !req.CanWrite {
		writeError(w, 403, "read_only")
		return
	}
	if req.ExpectedRevision < 0 || len(req.DocumentID) > 128 {
		writeError(w, 400, "invalid_request")
		return
	}
	if len(req.TagFilter) != 0 && (req.Action != "overview" || req.ListMode != "main") {
		writeError(w, 400, "invalid_request")
		return
	}
	var data any
	var err error
	if feedbackAction {
		data, err = s.executeQAFeedback(r.Context(), req, configured)
	} else if strings.HasPrefix(req.Action, "business_") {
		data, err = s.executeBusiness(r.Context(), req)
	} else {
		data, err = s.executeLifecycle(r.Context(), req)
	}
	if err == nil && req.Action == "qa_feedback_submit" && s.feedbackNotify != nil {
		if result, ok := data.(business.Result); ok && result.NotifyPending() {
			s.feedbackNotify(r.Context(), req.TenantID, req.KnowledgeBaseID, result.ID)
		}
	}
	if err != nil {
		status, code := 400, "invalid_configuration"
		if errors.Is(err, lifecycle.ErrConfigurationConflict) || errors.Is(err, lineage.ErrConflict) || errors.Is(err, business.ErrConflict) || errors.Is(err, cleanup.ErrConflict) || errors.Is(err, store.ErrAttachmentConflict) {
			status, code = 409, "revision_conflict"
		}
		if errors.Is(err, errScopeNotConfigured) {
			status, code = 403, "scope_not_configured"
		}
		if errors.Is(err, errNotFound) {
			status, code = 404, "document_not_found"
		}
		if errors.Is(err, business.ErrNotFound) || errors.Is(err, corrections.ErrNotFound) {
			status, code = 404, "not_found"
		}
		if errors.Is(err, errDatabase) || errors.Is(err, lineage.ErrUnavailable) || errors.Is(err, business.ErrUnavailable) || errors.Is(err, corrections.ErrUnavailable) {
			status, code = 503, "management_unavailable"
		}
		writeError(w, status, code)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "tenant_id": req.TenantID, "knowledge_base_id": req.KnowledgeBaseID, "data": data})
}

var errNotFound = errors.New("document not found")
var errDatabase = errors.New("management database unavailable")
var errScopeNotConfigured = errors.New("scope not configured")
