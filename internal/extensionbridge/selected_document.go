package extensionbridge

import (
	"context"
	"maps"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Tencent/WeKnora/internal/modelcontext"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

type selectedDocumentKey struct{}
type selectedDocument struct {
	run     SourceRunHandle
	doc     string
	once    sync.Once
	checked atomic.Pointer[selectedDocumentProof]
}

type selectedDocumentProof struct {
	step    string
	sources []types.FeedbackCitationAnchor
}

// SelectedDocumentFeedbackEnabled does not alter the retrieval or generation path.
func SelectedDocumentFeedbackEnabled(ctx context.Context) bool {
	return selectedDocumentFor(ctx) != nil
}

func selectedDocumentFor(ctx context.Context) *selectedDocument {
	s, _ := ctx.Value(selectedDocumentKey{}).(*selectedDocument)
	if s == nil || ctx.Err() != nil || MultiKBEvidenceEnabled(ctx) {
		return nil
	}
	run, ok := SourceRunFromContext(ctx)
	tenant, _ := types.TenantIDFromContext(ctx)
	if !ok || s.run != run || tenant != run.Scope.TenantID {
		return nil
	}
	return s
}

// Only the initial, budgeted native search can supply a tool proof. No proof
// or source version is ever added to tool results, prompts or model arguments.
func CaptureSelectedDocumentSearch(ctx context.Context, rows []*types.SearchResult) {
	s := selectedDocumentFor(ctx)
	step, _ := ctx.Value(sourceStepKey{}).(string)
	if s != nil && sourceID(step) && ctx.Value(sourceUnknownKey{}) != true {
		s.check(ctx, rows, step)
	}
}

func (s *selectedDocument) check(ctx context.Context, rows []*types.SearchResult, step string) {
	s.once.Do(func() {
		var inputs []SourceInput
		seen := map[string]bool{}
		kb := s.run.Scope.KnowledgeBaseID
		for _, r := range rows {
			if r == nil || r.KnowledgeBaseID != kb || r.KnowledgeID != s.doc || !sourceID(r.ID) || seen[r.ID] {
				return
			}
			seen[r.ID] = true
			if r.ChunkType != string(types.ChunkTypeText) || r.ContentRewritten || len(r.CitationSources) > 0 || strings.TrimSpace(r.Content) == "" {
				continue
			}
			if len(inputs) == 0 {
				if r.KnowledgeTitle != "" {
					inputs = append(inputs, SourceInput{DocumentID: s.doc, Field: "title", ValueHash: SourceFieldHash(r.KnowledgeTitle)})
				} else if r.KnowledgeFilename != "" {
					inputs = append(inputs, SourceInput{DocumentID: s.doc, Field: "file_name", ValueHash: SourceFieldHash(r.KnowledgeFilename)})
				}
			}
			inputs = append(inputs, SourceInput{DocumentID: s.doc, ChunkID: r.ID, Field: "content", ValueHash: SourceFieldHash(r.Content)},
				SourceInput{DocumentID: s.doc, ChunkID: r.ID, Field: "content_revision", ValueHash: SourceFieldHash(r.ContentRevision)})
		}
		if len(inputs) == 0 {
			return
		}
		q, _ := ctx.Value(correctionQueryKey{}).(correctionQuery)
		// Never pass this private, one-document grant back to the QA pipeline.
		state := &multiEvidence{grants: map[string]*nativeSliceGrant{kb: {tenant: s.run.Scope.TenantID, docs: map[string]bool{s.doc: true}}}}
		checked, err := CheckEvidenceSlice(context.WithValue(ctx, multiEvidenceKey{}, state), kb, inputs, q.query, q.question)
		if err != nil || ctx.Err() != nil || len(checked.FeedbackSources) == 0 {
			return
		}
		// The Agent reconstructs references from the acknowledged result, not
		// from retrieval metadata. Detect a stale native pin before it is lost.
		for _, r := range rows {
			if v := r.Metadata["source_version_id"]; v != "" && v != checked.Versions[s.doc] {
				return
			}
		}
		s.checked.Store(&selectedDocumentProof{step: step, sources: checked.FeedbackSources})
	})
}

// BindSelectedDocumentFeedback runs before dispatch. Only exact bodies in the
// final provider input can acquire pins. Failure leaves native QA unchanged.
func BindSelectedDocumentFeedback(ctx context.Context, reg *modelcontext.Registry, messages []chat.Message, rows []*types.SearchResult, agent bool, call *SourceCall) []types.FeedbackCitationAnchor {
	s := selectedDocumentFor(ctx)
	if s == nil || len(rows) == 0 {
		return nil
	}
	if !agent {
		s.check(ctx, rows, "")
	}
	proof := s.checked.Load()
	if proof == nil || agent != (proof.step != "") || ctx.Err() != nil {
		return nil
	}
	for _, item := range call.CorrectionItems() {
		if item.DocumentID == s.doc && item.VersionID != proof.sources[0].VersionID {
			return nil
		}
	}
	if agent {
		// Consumed tool outputs already bind this run, result and rendered hash.
		// Filter by the producing step: another search or a replay cannot stand in.
		var provider []chat.Message
		for _, out := range consumedToolOutputsFromContext(ctx) {
			if out.StepID != proof.step {
				continue
			}
			for _, m := range messages {
				if m.TurnID == "" && m.Role == "tool" && m.Name == "search_knowledge" && m.ToolCallID == out.ToolCallID {
					provider = append(provider, m)
				}
			}
		}
		if len(provider) != 1 {
			return nil
		}
		messages = provider
	}
	sources := reg.ConsumedFeedbackSources(proof.sources, messages, agent)
	var matched []types.FeedbackCitationAnchor
	for _, a := range sources {
		for i, r := range rows {
			if r == nil || r.ID != a.ChunkID || r.KnowledgeID != a.DocumentID || r.KnowledgeBaseID != a.KnowledgeBaseID ||
				r.ChunkType != string(types.ChunkTypeText) || r.ContentRewritten || len(r.CitationSources) != 0 || SourceFieldHash(r.Content) != a.ContentHash {
				continue
			}
			if v := r.Metadata["source_version_id"]; v != "" && v != a.VersionID {
				continue
			}
			ref := *r
			ref.Metadata = maps.Clone(r.Metadata)
			if ref.Metadata == nil {
				ref.Metadata = map[string]string{}
			}
			ref.Metadata["source_version_id"] = a.VersionID
			// One card group per parent, on a copy of an exact consumed chunk.
			// Do not change source grants, native rows, model input, or tools.
			if len(matched) == 0 {
				attachSelectedDownloads(ctx, a, ref.Metadata)
			}
			rows[i] = &ref
			matched = append(matched, a)
			break
		}
	}
	return matched
}
