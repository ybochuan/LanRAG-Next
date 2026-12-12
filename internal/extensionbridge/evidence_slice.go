package extensionbridge

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Tencent/WeKnora/internal/types"
)

const evidenceSlicePath = "/bridge/check-evidence-slice"
const MaxEvidenceSliceChunks = 64
const MaxEvidenceSliceDocs = 32

// Keep the checker strict; callers may budget already-authorized candidates before asking.
var ErrEvidenceSliceBudget = fmt.Errorf("evidence slice budget: %w", ErrUnattributed)

type multiEvidenceKey struct{}
type nativeSliceGrant struct {
	tenant            uint64
	conflict, whole   bool
	currentRestricted bool
	docs              map[string]bool
}
type multiEvidence struct {
	grants     map[string]*nativeSliceGrant
	mu         sync.Mutex
	attempts   int
	singleOnly bool // Leave the legacy multi-KB execution branch unchanged.
}

func withMultiKBEvidence(ctx context.Context, user, session, attempt string, targets types.SearchTargets) context.Context {
	state := &multiEvidence{grants: map[string]*nativeSliceGrant{}}
	if sourceID(user) && sourceID(session) && sourceID(attempt) {
		for _, t := range targets {
			if t == nil || !sourceID(t.KnowledgeBaseID) {
				continue
			}
			tenant := t.TenantID
			if tenant == 0 {
				tenant, _ = types.TenantIDFromContext(ctx)
			}
			g := state.grants[t.KnowledgeBaseID]
			if g == nil {
				g = &nativeSliceGrant{tenant: tenant, docs: map[string]bool{}}
				state.grants[t.KnowledgeBaseID] = g
			}
			if tenant == 0 || g.tenant != tenant {
				g.conflict = true
				continue
			}
			if len(t.TagIDs) > 0 || len(t.ScopeTagIDs) > 0 {
				g.currentRestricted = true
			}
			if len(t.TagIDs) > 0 {
				continue
			} // A physical chunk-tag filter cannot be widened to document scope.
			if t.Type == types.SearchTargetTypeKnowledgeBase && len(t.ScopeTagIDs) == 0 && len(t.KnowledgeIDs) == 0 {
				g.whole = true
			}
			if t.Type == types.SearchTargetTypeKnowledge {
				for _, d := range t.KnowledgeIDs {
					if sourceID(d) {
						g.docs[d] = true
					}
				}
			}
		}
	}
	return context.WithValue(ctx, multiEvidenceKey{}, state)
}

func MultiKBEvidenceEnabled(ctx context.Context) bool {
	s, ok := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	return ok && !s.singleOnly
}

// CurrentEvidenceEnabled requires a native request grant, not a model-supplied scope.
func CurrentEvidenceEnabled(ctx context.Context) bool {
	s, ok := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if !ok {
		return false
	}
	for _, g := range s.grants {
		if !g.conflict && !g.currentRestricted && (g.whole || len(g.docs) > 0) {
			return true
		}
	}
	return false
}

type evidenceSliceRequest struct {
	currentEvidence        bool // Only conveyed by a capability header; old Hosts read the same DTO.
	parentChecklist        bool
	allowAncillaryOmission bool           // negotiated out of band; old Host sees the unchanged strict body
	Grants                 []relatedGrant `json:"grants,omitempty"`
	Inputs                 []SourceInput  `json:"inputs"`
	Query                  string         `json:"query"`
	Question               string         `json:"question"`
}

// EvidenceSliceResult binds only the supplied fields. It is never a model-run or copy credential.
type EvidenceSliceResult struct {
	// Constructed locally from server-bound inputs AFTER validating the complete Host response.
	FeedbackSources             []types.FeedbackCitationAnchor `json:"-"`
	OmittedAncillaryDocumentIDs []string                       `json:"omitted_ancillary_document_ids,omitempty"`
	CurrentEvidence             bool                           `json:"current_evidence,omitempty"`
	CurrentDocumentIDs          []string                       `json:"current_document_ids,omitempty"`
	UnavailableDocumentIDs      []string                       `json:"unavailable_document_ids,omitempty"`
	Status                      string                         `json:"status"`
	Versions                    map[string]string              `json:"versions"`
	CorrectionItems             []types.CorrectionReference    `json:"correction_items,omitempty"`
	CorrectionContent           string                         `json:"correction_content,omitempty"`
	AnnotationPolicy            string                         `json:"annotation_policy,omitempty"`
	DeadlinePolicy              string                         `json:"deadline_policy,omitempty"`
}

func CheckNativeEvidenceSlice(ctx context.Context, kb string, inputs []SourceInput, query, question string) (EvidenceSliceResult, error) {
	return checkEvidenceSlice(ctx, kb, inputs, query, question, true, false)
}

func CheckEvidenceSlice(ctx context.Context, kbID string, inputs []SourceInput, query, question string) (EvidenceSliceResult, error) {
	return checkEvidenceSlice(ctx, kbID, inputs, query, question, false, false)
}

// CheckCurrentEvidenceSlice can verify unversioned current rows without conferring version rights.
func CheckCurrentEvidenceSlice(ctx context.Context, kbID string, inputs []SourceInput, query, question string) (EvidenceSliceResult, error) {
	return checkEvidenceSlice(ctx, kbID, inputs, query, question, true, true)
}

func checkEvidenceSlice(ctx context.Context, kbID string, inputs []SourceInput, query, question string, native, current bool) (EvidenceSliceResult, error) {
	var zero EvidenceSliceResult
	state, ok := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if !ok || !sourceID(kbID) || len(inputs) == 0 || len(inputs) > 256 || strings.TrimSpace(query) == "" || strings.TrimSpace(question) == "" || len(query) > 4096 || len(question) > 4096 {
		return zero, ErrUnattributed
	}
	g := state.grants[kbID]
	if g == nil || g.conflict {
		return zero, ErrUnattributed
	}
	// Existing scope-tag grants still support fixed provenance. Only upgrade
	// to versionless current evidence when the grant needs no tag widening.
	current = current && !g.currentRestricted
	docs := map[string]bool{}
	chunks := map[[2]string]bool{}
	revisions := map[[2]string]bool{}
	for _, f := range inputs {
		if !sourceID(f.DocumentID) || (!g.whole && !g.docs[f.DocumentID]) || !sourceDigest(f.ValueHash) {
			return zero, ErrUnattributed
		}
		docs[f.DocumentID] = true
		switch f.Field {
		case "content", "content_revision":
			if !sourceID(f.ChunkID) {
				return zero, ErrUnattributed
			}
			if f.Field == "content" {
				chunks[[2]string{f.DocumentID, f.ChunkID}] = true
			} else {
				revisions[[2]string{f.DocumentID, f.ChunkID}] = true
			}
		case "title", "file_name":
			if f.ChunkID != "" {
				return zero, ErrUnattributed
			}
		default:
			return zero, ErrUnattributed
		}
	}
	if len(chunks) == 0 {
		return zero, ErrUnattributed
	}
	if len(chunks) > MaxEvidenceSliceChunks || len(docs) > MaxEvidenceSliceDocs {
		return zero, ErrEvidenceSliceBudget
	}
	state.mu.Lock()
	state.attempts++
	over := state.attempts > 32
	state.mu.Unlock()
	if over {
		return zero, ErrUnattributed
	}
	grants, _ := relatedGrants(ctx, state, g.tenant)
	for d := range docs {
		if !relatedAllowed(grants, RelatedAnchor{KnowledgeBaseID: kbID, DocumentID: d}) {
			return zero, ErrUnattributed
		}
	}
	list := native && g.whole && len(g.docs) == 0 && len(docs) > 1 && ParentChecklist(question) && !specificAnnex.MatchString(query) && ctx.Value(strictNamedDocumentKey{}) != true
	allow := native && g.whole && len(g.docs) == 0 && len(docs) > 1 && !asksForAttachment(query) && !asksForAttachment(question) && ctx.Value(strictNamedDocumentKey{}) != true
	var out EvidenceSliceResult
	if err := sourceCall(ctx, evidenceSlicePath, sourceRequest{Scope: SourceScope{g.tenant, kbID}, Slice: &evidenceSliceRequest{currentEvidence: current, parentChecklist: list, allowAncillaryOmission: allow, Inputs: inputs, Query: query, Question: question, Grants: grants}}, &out); err != nil {
		return zero, err
	}
	if !out.validSliceCoverage(docs, chunks, revisions, allow || list, current) || len(out.CorrectionItems) > 6 || len(out.CorrectionContent) > 6000 || len(out.AnnotationPolicy) > 800 || len(out.DeadlinePolicy) > 800 {
		return zero, ErrUnattributed
	}
	switch out.Status {
	case "checked_no_match", "project_required":
		if len(out.CorrectionItems) != 0 || out.CorrectionContent != "" || out.AnnotationPolicy != "" {
			return zero, ErrUnattributed
		}
	case "applied":
		if len(out.CorrectionItems) == 0 || out.CorrectionContent == "" || out.AnnotationPolicy == "" || out.DeadlinePolicy != "" {
			return zero, ErrUnattributed
		}
	default:
		return zero, ErrUnattributed
	}
	seen := map[string]bool{}
	for _, item := range out.CorrectionItems {
		if !sourceID(item.ID) || seen[item.ID] || item.Revision < 1 || !sourceID(item.VersionID) || out.Versions[item.DocumentID] != item.VersionID || !chunks[[2]string{item.DocumentID, item.ChunkID}] {
			return zero, ErrUnattributed
		}
		seen[item.ID] = true
	}
	if caller, ok := types.TenantIDFromContext(ctx); ok && caller == g.tenant && out.Status != "project_required" {
		for _, f := range inputs {
			if f.Field == "content" && sourceID(out.Versions[f.DocumentID]) {
				out.FeedbackSources = append(out.FeedbackSources, types.FeedbackCitationAnchor{TenantID: caller, KnowledgeBaseID: kbID, DocumentID: f.DocumentID, VersionID: out.Versions[f.DocumentID], ChunkID: f.ChunkID, ContentHash: f.ValueHash})
			}
		}
	}
	return out, nil
}
