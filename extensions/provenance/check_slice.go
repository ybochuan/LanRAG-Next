package provenance

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/guidance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

type SliceRequest struct {
	CurrentEvidence        bool `json:"-"`
	correctionsOff         bool
	ParentChecklist        bool            `json:"-"`
	AllowAncillaryOmission bool            `json:"-"`
	Grants                 []relatedGrant  `json:"grants,omitempty"`
	Inputs                 []InputEvidence `json:"inputs"`
	Query                  string          `json:"query"`
	Question               string          `json:"question"`
}
type SliceResult struct {
	CurrentEvidence             bool                   `json:"current_evidence,omitempty"`
	CurrentDocumentIDs          []string               `json:"current_document_ids,omitempty"`
	UnavailableDocumentIDs      []string               `json:"unavailable_document_ids,omitempty"`
	OmittedAncillaryDocumentIDs []string               `json:"omitted_ancillary_document_ids,omitempty"`
	Status                      string                 `json:"status"`
	Versions                    map[string]string      `json:"versions"`
	CorrectionItems             []corrections.Identity `json:"correction_items,omitempty"`
	CorrectionContent           string                 `json:"correction_content,omitempty"`
	AnnotationPolicy            string                 `json:"annotation_policy,omitempty"`
	DeadlinePolicy              string                 `json:"deadline_policy,omitempty"`
}
type readOnlySliceVerifier interface {
	VerifySliceDocument(context.Context, Scope, string, []InputEvidence) (SourceRef, error)
}

// Only the QA service-to-service contract carries native search-target grants.
// The copy ledger and its stored manifests remain single-library contracts.
func (s *HTTPServer) sliceGrants(scope Scope, input []relatedGrant) ([]relatedGrant, error) {
	return s.filteredSliceGrants(scope, input, false)
}

func (s *HTTPServer) filteredSliceGrants(scope Scope, input []relatedGrant, current bool) ([]relatedGrant, error) {
	if input == nil {
		return nil, nil
	} // older clients can verify only their own KB
	if len(input) == 0 || len(input) > 64 {
		return nil, ErrInvalid
	}
	seen := map[string]bool{}
	n := 0
	out := make([]relatedGrant, 0, len(input))
	for _, g := range input {
		if !id(g.KB) || seen[g.KB] || g.Whole != (len(g.Docs) == 0) {
			return nil, ErrInvalid
		}
		seen[g.KB] = true
		n += len(g.Docs)
		if n > 256 {
			return nil, ErrInvalid
		}
		for _, d := range g.Docs {
			if !id(d) {
				return nil, ErrInvalid
			}
		}
		if s.scopes[Scope{scope.TenantID, g.KB}] && (current || s.correctionKBs == nil || slices.Contains(s.correctionKBs, g.KB)) {
			out = append(out, g)
		}
	}
	return out, nil
}
func sliceAllowed(scope Scope, target dependencies.SourceRef, gs []relatedGrant) bool {
	if gs == nil {
		return target.KnowledgeBaseID == scope.KnowledgeBaseID
	}
	for _, g := range gs {
		if g.KB == target.KnowledgeBaseID {
			return g.Whole || slices.Contains(g.Docs, target.DocumentID)
		}
	}
	return false
}

// A pin is an internally verified prerequisite, not an answer/copy source.
func (r *Runs) slicePinsTx(ctx context.Context, tx *sql.Tx, s Scope, refs []SourceRef, gs []relatedGrant) (map[dependencies.SourceRef]bool, error) {
	out := map[dependencies.SourceRef]bool{}
	versions := map[[2]string]string{}
	add := func(v dependencies.SourceRef) bool {
		key := [2]string{v.KnowledgeBaseID, v.DocumentID}
		if !id(v.VersionID) || !sliceAllowed(s, v, gs) || versions[key] != "" && versions[key] != v.VersionID {
			return false
		}
		versions[key] = v.VersionID
		out[v] = true
		return len(out) <= 64
	}
	for _, ref := range refs {
		if !add(dependencies.SourceRef{KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: ref.DocumentID, VersionID: ref.VersionID}) {
			return nil, ErrEvidence
		}
		a, e := dependencies.LoadTx(ctx, tx, dependencies.Scope{TenantID: s.TenantID, KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: ref.DocumentID})
		if e != nil || a.ReadBlocked(r.now().UTC()) {
			return nil, ErrEvidence
		}
		for _, dep := range a.Sources {
			if !add(dep) {
				return nil, ErrEvidence
			}
		}
	}
	return out, nil
}

// CheckSlice binds current source fields and reviewed corrections, not a serialized
// model call. No source heads, run records, guidance quota or copy authority are created.
func (r *Runs) CheckSlice(ctx context.Context, s Scope, q SliceRequest) (SliceResult, error) {
	var zero SliceResult
	v, ok := r.verifier.(readOnlySliceVerifier)
	if !ok || !r.available() {
		return zero, ErrUnavailable
	}
	if !validScope(s) || strings.TrimSpace(q.Query) == "" || strings.TrimSpace(q.Question) == "" || !corrections.ValidQuery(q.Query) || !corrections.ValidQuery(q.Question) || len(q.Inputs) == 0 || len(q.Inputs) > 256 {
		return zero, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	byDoc := map[string][]InputEvidence{}
	chunks := map[[2]string]bool{}
	docsWithContent := map[string]bool{}
	for _, f := range q.Inputs {
		if !id(f.DocumentID) || !digest(f.ValueHash) {
			return zero, ErrInvalid
		}
		if !sliceAllowed(s, dependencies.SourceRef{KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: f.DocumentID}, q.Grants) {
			return zero, ErrEvidence
		}
		switch f.Field {
		case "content", "content_revision":
			if !id(f.ChunkID) {
				return zero, ErrInvalid
			}
			if f.Field == "content" {
				chunks[[2]string{f.DocumentID, f.ChunkID}] = true
				docsWithContent[f.DocumentID] = true
			}
		case "title", "file_name":
			if f.ChunkID != "" {
				return zero, ErrInvalid
			}
		default:
			return zero, ErrInvalid
		}
		byDoc[f.DocumentID] = append(byDoc[f.DocumentID], f)
	}
	if len(byDoc) > 32 || len(chunks) > 64 || len(docsWithContent) != len(byDoc) {
		return zero, ErrInvalid
	}
	if q.CurrentEvidence {
		if len(q.Grants) == 0 {
			return zero, ErrEvidence
		}
		return r.checkCurrentSlice(ctx, s, q, v, byDoc, chunks)
	}
	// A checklist excludes native unversioned child bodies before pinning.
	// This grants neither a download nor permission to use any child field.
	separated := map[string]string{}
	if q.ParentChecklist && len(byDoc) > 1 && slices.ContainsFunc(q.Grants, func(g relatedGrant) bool { return g.KB == s.KnowledgeBaseID && g.Whole }) {
		reader, ok := r.verifier.(sliceAttachmentReader)
		if !ok {
			return zero, ErrUnavailable
		}
		ids := make([]string, 0, len(byDoc))
		for d := range byDoc {
			ids = append(ids, d)
		}
		live, err := reader.SliceAttachmentDocuments(ctx, s, ids)
		if err != nil {
			return zero, ErrUnavailable
		}
		native := map[string]NativeAttachmentIdentity{}
		for _, d := range live {
			if d.TenantID != s.TenantID || d.KnowledgeBaseID != s.KnowledgeBaseID || byDoc[d.ID] == nil || native[d.ID].ID != "" {
				return zero, ErrEvidence
			}
			native[d.ID] = d
		}
		err = r.db.View(ctx, func(tx *sql.Tx) error {
			for _, d := range native {
				parent := native[d.ParentDocumentID]
				if !d.IsAttachment || parent.ID == "" || parent.IsAttachment {
					continue
				}
				ok, err := checklistChildTx(ctx, tx, s, d.ID, parent.ID)
				if err != nil {
					return err
				}
				if ok {
					separated[d.ID] = parent.ID
				}
			}
			return nil
		})
		if err != nil {
			return zero, ErrEvidence
		}
	}
	versions := map[string]string{}
	absent := map[string]string{}
	var refs []SourceRef
	for doc, fs := range byDoc {
		if separated[doc] != "" {
			continue
		}
		ref, err := v.VerifySliceDocument(ctx, s, doc, fs)
		if errors.Is(err, ErrUnavailable) {
			return zero, ErrUnavailable
		}
		var missing *UnregisteredSliceSource
		if q.AllowAncillaryOmission && q.Grants != nil && errors.As(err, &missing) && digest(missing.FileHashDigest) {
			absent[doc] = missing.FileHashDigest
			continue
		}
		if err != nil || ref.DocumentID != doc || !id(ref.VersionID) {
			return zero, ErrEvidence
		}
		versions[doc] = ref.VersionID
		refs = append(refs, ref)
	}
	var live map[string]NativeAttachmentIdentity
	if len(absent) > 0 {
		var err error
		live, err = r.ancillaryMetadata(ctx, s, absent, versions)
		if err != nil {
			return zero, err
		}
	}
	var prepared map[dependencies.SourceRef]bool
	err := r.db.View(ctx, func(tx *sql.Tx) error {
		var e error
		prepared, e = r.slicePinsTx(ctx, tx, s, refs, q.Grants)
		return e
	})
	if err != nil || len(prepared) > 64 {
		return zero, ErrEvidence
	}
	for ref := range prepared {
		if ref.KnowledgeBaseID == s.KnowledgeBaseID && versions[ref.DocumentID] == ref.VersionID {
			continue
		}
		got, e := v.VerifySliceDocument(ctx, Scope{s.TenantID, ref.KnowledgeBaseID}, ref.DocumentID, nil)
		if errors.Is(e, ErrUnavailable) {
			return zero, ErrUnavailable
		}
		if e != nil || got != (SourceRef{ref.DocumentID, ref.VersionID}) {
			return zero, ErrEvidence
		}
	}
	var pins []corrections.SlicePin
	for pair := range chunks {
		if versions[pair[0]] == "" {
			continue
		}
		pins = append(pins, corrections.SlicePin{DocumentID: pair[0], VersionID: versions[pair[0]], ChunkID: pair[1]})
	}
	out := SliceResult{Versions: versions, Status: "checked_no_match"}
	err = r.db.View(ctx, func(tx *sql.Tx) error {
		fresh, ok := r.ledger.authority.(FreshAuthority)
		if !ok {
			return ErrUnavailable
		}
		current, e := r.slicePinsTx(ctx, tx, s, refs, q.Grants)
		if e != nil || !maps.Equal(current, prepared) {
			return ErrEvidence
		}
		byKB := map[string][]SourceRef{}
		for p := range current {
			byKB[p.KnowledgeBaseID] = append(byKB[p.KnowledgeBaseID], SourceRef{p.DocumentID, p.VersionID})
		}
		for kb, rs := range byKB {
			if err := fresh.VerifyCurrentTx(ctx, tx, Scope{s.TenantID, kb}, rs); err != nil {
				return ErrEvidence
			}
		}
		now := r.now().UTC()
		for child, parent := range separated {
			ok, e := checklistChildTx(ctx, tx, s, child, parent)
			if e != nil || !ok || versions[parent] == "" {
				return ErrEvidence
			}
			out.OmittedAncillaryDocumentIDs = append(out.OmittedAncillaryDocumentIDs, child)
		}
		readable := maps.Clone(prepared)
		for d := range absent {
			child := live[d]
			parent := live[child.ParentDocumentID]
			if e := checkAncillaryTx(ctx, tx, s, child, parent, versions[parent.ID]); e != nil {
				return e
			}
			readable[dependencies.SourceRef{KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: d}] = true
			out.OmittedAncillaryDocumentIDs = append(out.OmittedAncillaryDocumentIDs, d)
		}
		sort.Strings(out.OmittedAncillaryDocumentIDs)
		for ref := range readable {
			if !sliceActiveTx(ctx, tx, Scope{s.TenantID, ref.KnowledgeBaseID}, ref.DocumentID, now) {
				return ErrEvidence
			}
		}
		return sliceCorrectionsTx(ctx, tx, s, q, now, pins, &out)
	})
	if err != nil {
		return zero, err
	}
	return out, nil
}

// Current text and fixed snapshots share the exact same lifecycle gate.
func sliceActiveTx(ctx context.Context, tx *sql.Tx, s Scope, doc string, now time.Time) bool {
	var from, until sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT a.effective_from,a.effective_until FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+store.LifecycleAnnotationJoinSQL+
		` WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=? AND c.state='active' AND `+store.CurrentQASourceSQL, args(s, doc, now.UnixMilli())...).Scan(&from, &until)
	effective, e := store.EffectiveAt(now, from, until)
	return err == nil && e == nil && effective
}

func sliceCorrectionsTx(ctx context.Context, tx *sql.Tx, s Scope, q SliceRequest, now time.Time, pins []corrections.SlicePin, out *SliceResult) error {
	matches, need, e := corrections.SliceEvidenceTx(ctx, tx, corrections.Scope{TenantID: s.TenantID, KnowledgeBaseID: s.KnowledgeBaseID}, now, pins, q.Query, q.Question)
	if e != nil {
		return e
	}
	sel, complete := guidance.SliceCorrectionSelection(matches, need)
	if !complete {
		return ErrEvidence
	}
	if len(sel.CorrectionItems) > 0 {
		out.Status = "applied"
		out.CorrectionContent = sel.CorrectionContent
		out.CorrectionItems = sel.CorrectionItems
		out.AnnotationPolicy = sel.AnnotationPolicy
	} else {
		out.DeadlinePolicy = deadlineEvidencePolicy
		if need {
			out.Status = "project_required"
		}
	}
	return nil
}
