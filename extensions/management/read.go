package management

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

type document struct {
	DocumentID          string                  `json:"document_id"`
	ParentDocumentID    string                  `json:"parent_document_id,omitempty"`
	ParentTitle         string                  `json:"parent_title,omitempty"`
	AttachmentSequence  int                     `json:"attachment_sequence,omitempty"`
	AttachmentCount     int                     `json:"attachment_count,omitempty"`
	MatchingAttachments int                     `json:"matching_attachments,omitempty"`
	SearchMatch         bool                    `json:"search_match,omitempty"`
	Title               string                  `json:"title,omitempty"`
	NativeTitle         string                  `json:"native_title,omitempty"`
	DisplayName         string                  `json:"display_name,omitempty"`
	MappingStatus       string                  `json:"mapping_status,omitempty"`
	AnnexOriginal       string                  `json:"annex_original,omitempty"`
	State               string                  `json:"state"`
	LastEventID         string                  `json:"last_event_id"`
	Annotations         lifecycle.Annotations   `json:"annotations"`
	BusinessFamily      *documentFamily         `json:"business_family,omitempty"`
	Degraded            bool                    `json:"degraded,omitempty"`
	DegradedReason      string                  `json:"degraded_reason,omitempty"`
	Governance          *documentGovernanceView `json:"governance,omitempty"`
	lifecycleVerified   bool
}

type documentFamily = store.DocumentFamily

// documentGovernanceView is a scoped read model for display. Retrieval and
// original-file access still evaluate their own live authorization.
type documentGovernanceView struct {
	TenantID        uint64          `json:"tenant_id"`
	KnowledgeBaseID string          `json:"knowledge_base_id"`
	DocumentID      string          `json:"document_id"`
	State           string          `json:"state"`
	LastEventID     string          `json:"last_event_id,omitempty"`
	EffectiveFrom   *time.Time      `json:"effective_from,omitempty"`
	EffectiveUntil  *time.Time      `json:"effective_until,omitempty"`
	ReviewDue       *time.Time      `json:"review_due,omitempty"`
	BusinessFamily  *documentFamily `json:"business_family,omitempty"`
	Verified        bool            `json:"verified"`
	MissingFacts    []string        `json:"missing_facts,omitempty"`
	DegradedReason  string          `json:"degraded_reason,omitempty"`
	LastSyncedAt    *time.Time      `json:"last_synced_at,omitempty"`
}

func (d document) governanceView(r Request, nativeDegraded bool) *documentGovernanceView {
	view := &documentGovernanceView{
		TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: d.DocumentID,
		State: d.State, EffectiveFrom: d.Annotations.EffectiveFrom, EffectiveUntil: d.Annotations.EffectiveUntil,
		ReviewDue: d.Annotations.ReviewDue, BusinessFamily: d.BusinessFamily,
		DegradedReason: d.DegradedReason,
	}
	if d.lifecycleVerified {
		view.LastEventID = d.LastEventID
	} else {
		view.MissingFacts = []string{"lifecycle_current"}
		if d.LastEventID != "" && view.DegradedReason == "" {
			view.DegradedReason = "lifecycle_inconsistent"
		}
	}
	if nativeDegraded && view.DegradedReason == "" {
		view.DegradedReason = "native_database_unavailable"
	}
	view.Verified = d.lifecycleVerified && view.DegradedReason == ""
	return view
}

// enrichAttachmentTitles overlays a recognised attachment name on documents
// whose native title is a generic annex filename. The native title survives in
// NativeTitle. Mapping status and original filename are exposed for every
// attachment, including attachments whose native title has already been renamed.
func (s *Server) enrichAttachmentTitles(ctx context.Context, r Request, documents []document) {
	if len(documents) == 0 {
		return
	}
	ids := make([]string, 0, len(documents))
	for _, d := range documents {
		ids = append(ids, d.DocumentID)
	}
	semantics, err := s.db.AttachmentSemantics(ctx, r.TenantID, ids)
	if err != nil || len(semantics) == 0 {
		return
	}
	for i := range documents {
		d := &documents[i]
		sem, ok := semantics[d.DocumentID]
		if !ok || sem.KnowledgeBaseID != r.KnowledgeBaseID ||
			r.ListMode == "children" && sem.ParentDocumentID != r.DocumentID {
			continue
		}
		if d.Title != "" {
			d.NativeTitle = d.Title
		}
		d.ParentDocumentID = sem.ParentDocumentID
		d.ParentTitle = sem.ParentTitle
		d.AttachmentSequence = sem.AttachmentSequence
		d.DisplayName = sem.DisplayName
		d.MappingStatus = sem.MappingStatus
		d.AnnexOriginal = sem.OriginalFilename
		if sem.DisplayName != "" && (d.Title == "" || (isGenericAnnexTitle(d.Title) && !strings.EqualFold(sem.DisplayName, d.Title))) {
			d.Title = sem.DisplayName
		}
	}
}

func isGenericAnnexTitle(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	if !strings.HasPrefix(t, "annex-") {
		return false
	}
	ext := filepath.Ext(t)
	return ext != "" && len(t) > len("annex-")+len(ext)
}

// enrichDocumentFamilies uses confirmed membership independently of projections.
func (s *Server) enrichDocumentFamilies(ctx context.Context, r Request, documents []document) error {
	if len(documents) == 0 {
		return nil
	}
	ids := make([]string, len(documents))
	for i := range documents {
		ids[i] = documents[i].DocumentID
	}
	families, err := s.db.DocumentFamilies(ctx, r.TenantID, r.KnowledgeBaseID, ids)
	if err != nil {
		return err
	}
	for i := range documents {
		if family, ok := families[documents[i].DocumentID]; ok {
			documents[i].BusinessFamily = &family
		} else {
			documents[i].BusinessFamily = nil
		}
	}
	return nil
}

func (s *Server) rules(ctx context.Context, r Request) (map[string]any, error) {
	resolved, local, err := lifecycle.NewConfiguration(s.db).ResolveForEdit(ctx, lifecycle.PolicyScope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID})
	if err != nil {
		return nil, errDatabase
	}
	return map[string]any{"rules": resolved, "rule_revision": local}, nil
}
func (s *Server) overview(ctx context.Context, r Request) (any, error) {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.PageSize == 0 {
		r.PageSize = 20
	}
	if r.Page < 1 || r.Page > 100000 || r.PageSize < 1 || r.PageSize > 100 {
		return nil, errors.New("invalid page")
	}
	counts := map[string]int{"pending": 0, "scheduled": 0, "active": 0, "stale": 0, "archived": 0, "superseded": 0, "failed": 0}
	if _, ok := counts[r.State]; r.State != "" && !ok {
		return nil, errors.New("invalid state")
	}
	r.Title = strings.TrimSpace(r.Title)
	if len(r.Title) > 1024 {
		return nil, errors.New("invalid title")
	}
	tenant := strconv.FormatUint(r.TenantID, 10)
	if r.ListMode != "" {
		return s.workbenchOverview(ctx, r, counts)
	}
	lifecycleInconsistent := false
	err := s.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT c.state,count(*) FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+` WHERE c.tenant_id=? AND c.knowledge_base_id=? AND `+store.LifecycleCurrentVerifiedSQL+` GROUP BY c.state`, tenant, r.KnowledgeBaseID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var state string
			var n int
			if err = rows.Scan(&state, &n); err != nil {
				rows.Close()
				return err
			}
			if _, ok := counts[state]; !ok {
				rows.Close()
				return errors.New("unknown lifecycle state")
			}
			counts[state] = n
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		var invalid int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+` WHERE c.tenant_id=? AND c.knowledge_base_id=? AND NOT (`+store.LifecycleCurrentVerifiedSQL+`)`, tenant, r.KnowledgeBaseID).Scan(&invalid); err != nil {
			return err
		}
		lifecycleInconsistent = invalid > 0
		return nil
	})
	if err != nil {
		return nil, errDatabase
	}
	ids, total, nativeDegraded, err := s.overviewPage(ctx, r, tenant)
	if err != nil {
		return nil, errDatabase
	}
	if !nativeDegraded && s.nativeDB != "" {
		// The workbench list follows native knowledges; state counts must use
		// the same membership instead of the older extension-only projection.
		nativeCounts, countErr := s.nativeOverviewCounts(ctx, tenant, r.KnowledgeBaseID)
		if countErr != nil {
			return nil, errDatabase
		}
		for state := range counts {
			counts[state] = 0
		}
		for state, n := range nativeCounts {
			counts[state] = n
		}
	}
	degraded, err := s.enrichOverviewRows(ctx, r, ids, nativeDegraded, lifecycleInconsistent)
	if err != nil {
		return nil, err
	}
	return s.overviewResponse(ctx, r, ids, total, counts, nativeDegraded, lifecycleInconsistent, degraded)
}

func (s *Server) enrichOverviewRows(ctx context.Context, r Request, ids []document, nativeDegraded, lifecycleInconsistent bool) (bool, error) {
	degraded := nativeDegraded || lifecycleInconsistent
	// Bounded page snapshots reuse the canonical date decoder and scoped policy read.
	if err := s.enrichDocumentFamilies(ctx, r, ids); err != nil {
		return false, errDatabase
	}
	scope := lifecycle.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}
	annotationDegraded, err := enrichOverviewAnnotations(ctx, lifecycle.NewMachine(s.db, nil), scope, ids)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errDatabase, err)
	}
	degraded = degraded || annotationDegraded
	// Attachments carry a generic native title (annex-N.docx). Overlay the
	// recognised semantic name for display only; native title and permissions
	// stay untouched.
	if r.ListMode == "" || r.ListMode == "children" {
		s.enrichAttachmentTitles(ctx, r, ids)
	}
	for i := range ids {
		if r.ListMode == "children" || r.ListMode == "orphans" {
			// Link membership was verified for the query. Semantic rows do not
			// authorize returning a parent identity or title.
			ids[i].ParentDocumentID, ids[i].ParentTitle = "", ""
		}
		ids[i].Governance = ids[i].governanceView(r, nativeDegraded)
	}
	return degraded, nil
}

type overviewAnnotationReader interface {
	AnnotationsForDocuments(context.Context, lifecycle.Scope, []string) (map[string]lifecycle.Annotations, error)
	Snapshot(context.Context, lifecycle.Scope) (lifecycle.Snapshot, error)
}

func overviewContextError(ctx context.Context, err error) error {
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func enrichOverviewAnnotations(ctx context.Context, reader overviewAnnotationReader, scope lifecycle.Scope, ids []document) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	degraded := false
	documentIDs := make([]string, len(ids))
	for i := range ids {
		documentIDs[i] = ids[i].DocumentID
	}
	annotations, batchErr := reader.AnnotationsForDocuments(ctx, scope, documentIDs)
	if err := overviewContextError(ctx, batchErr); err != nil {
		return false, err
	}
	if batchErr == nil {
		for i := range ids {
			ids[i].Annotations = annotations[ids[i].DocumentID]
		}
	} else {
		// Preserve per-document degradation if a malformed annotation still
		// prevents a batch read.
		for i := range ids {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			scope.DocumentID = ids[i].DocumentID
			snap, err := reader.Snapshot(ctx, scope)
			if stopErr := overviewContextError(ctx, err); stopErr != nil {
				return false, stopErr
			}
			if err != nil {
				ids[i].Degraded = true
				ids[i].DegradedReason = "lifecycle_inconsistent"
				degraded = true
				continue
			}
			ids[i].Annotations = snap.Annotations
		}
	}
	return degraded, nil
}

func (s *Server) overviewResponse(ctx context.Context, r Request, ids []document, total int, counts map[string]int, nativeDegraded, lifecycleInconsistent, degraded bool) (map[string]any, error) {
	rules, err := s.rules(ctx, r)
	if err != nil {
		return nil, err
	}
	if summary := s.cleanupSummary(ctx, r); summary != nil {
		rules["cleanup"] = summary
	}
	rules["counts"] = counts
	rules["total"] = total
	rules["page"] = r.Page
	rules["page_size"] = r.PageSize
	rules["documents"] = ids
	rules["can_write"] = r.CanWrite
	rules["degraded"] = degraded
	if degraded {
		switch {
		case nativeDegraded && lifecycleInconsistent:
			rules["degraded_reason"] = "native_database_unavailable,lifecycle_inconsistent"
		case lifecycleInconsistent:
			rules["degraded_reason"] = "lifecycle_inconsistent"
		default:
			rules["degraded_reason"] = "native_database_unavailable"
		}
	}
	return rules, nil
}
