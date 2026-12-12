package tools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
)

const projectClarification = "Answer only independent facts from the remaining sources. Ask which project applies before giving any project-dependent conclusion."

type checkedSearchKey struct{}
type checkedSearchRequest struct {
	partialScope   bool
	exploreRelated bool
	check          sliceChecker
	question       string
	answer         *CheckedKnowledge
}

// CheckedKnowledge is transient, not authority to replay a response.
type CheckedKnowledge struct {
	omittedCardKB              map[string]bool                // do not recirculate a skipped file as a download card
	FeedbackSources            []types.FeedbackCitationAnchor `json:"-"`
	RelatedStatus              string
	RelationHints              []extensionbridge.RelatedHint `json:"-"`
	AttachmentStates           map[string]extensionbridge.BoundAttachmentState
	Result                     *types.ToolResult
	Refs                       []*types.SearchResult
	Status, Policy, Correction string
}

func (t *ToolRegistry) SearchCheckedKnowledge(ctx context.Context, query, question string) (*CheckedKnowledge, error) {
	return t.searchWithCheckedRelated(ctx, query, question, extensionbridge.CheckCurrentEvidenceSlice, true)
}

func (t *ToolRegistry) searchCheckedKnowledge(ctx context.Context, query, question string, check sliceChecker) (*CheckedKnowledge, error) {
	return t.searchWithCheckedRelated(ctx, query, question, check, false)
}
func (t *ToolRegistry) searchWithCheckedRelated(ctx context.Context, query, question string, check sliceChecker, relations bool) (*CheckedKnowledge, error) {
	body, err := json.Marshal(SearchKnowledgeInput{Query: query})
	if err != nil {
		return nil, err
	}
	return t.executeChecked(ctx, body, question, check, relations)
}

// ExecuteCheckedSearch keeps model-issued query arguments (including narrowing
// filters) on the same native dispatcher and proof path as the opening search.
func (t *ToolRegistry) ExecuteCheckedSearch(ctx context.Context, body json.RawMessage, question string) (*CheckedKnowledge, error) {
	return t.executeChecked(ctx, body, question, extensionbridge.CheckCurrentEvidenceSlice, true)
}

func (t *ToolRegistry) executeChecked(ctx context.Context, body json.RawMessage, question string, check sliceChecker, relations bool) (*CheckedKnowledge, error) {
	req := &checkedSearchRequest{question: question, check: check, exploreRelated: relations}
	// Use the normal dispatcher, including its per-call runtime authority fence,
	// argument schema validation, timeout and native execution middleware.
	if t == nil {
		return nil, errors.New("knowledge search is unavailable")
	}
	native, err := t.GetTool(ToolSearchKnowledge)
	if _, ok := native.(*SearchKnowledgeTool); err != nil || !ok {
		return nil, errors.New("native knowledge search is unavailable")
	}
	res, err := t.ExecuteTool(context.WithValue(ctx, checkedSearchKey{}, req), ToolSearchKnowledge, body)
	if err != nil || req.answer == nil || res == nil || !res.Success || req.answer.Result != res {
		return nil, errors.New("knowledge sources unavailable")
	}
	return req.answer, nil
}

type sliceChecker func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error)

// Check actual hits before exposing the first tool event, image or reference.
// Never pass through the original mixed tool result or its metadata.
func checkedKnowledgeResults(ctx context.Context, final []*searchResultWithMeta, query, question string, check sliceChecker, partial bool) *CheckedKnowledge {
	type group struct {
		names   []string
		inputs  []extensionbridge.SourceInput
		checked extensionbridge.EvidenceSliceResult
		ok      bool
	}
	groups := map[string]*group{}
	// A chunk handle must have one unambiguous KB, document and body.
	// Keep ambiguous rows out of both the proof and the final render.
	byID := make(map[string]*searchResultWithMeta)
	var candidates []*searchResultWithMeta
	seenFields := map[string]map[extensionbridge.SourceInput]bool{}
	var order []string
	// Native search also ranks derived summaries. They are discovery signals,
	// never original text: check only retained native rows of each document.
	type documentKey struct{ kb, doc string }
	summaryDocuments := map[documentKey]bool{}
	for _, r := range final {
		if r == nil || r.SearchResult == nil || r.KnowledgeBaseID == "" {
			partial = true
			continue
		}
		kb := r.KnowledgeBaseID
		if r.ChunkType == string(types.ChunkTypeSummary) {
			summaryDocuments[documentKey{kb, r.KnowledgeID}] = true
			continue
		}
		if r.SearchResult.KnowledgeBaseID != kb || r.ID == "" || r.KnowledgeID == "" || r.ContentRewritten || len(r.CitationSources) != 0 || strings.TrimSpace(r.Content) == "" || r.ChunkType != string(types.ChunkTypeText) {
			partial = true
			continue
		}
		if prev, duplicate := byID[r.ID]; duplicate {
			if prev != nil && (prev.KnowledgeBaseID != kb || prev.KnowledgeID != r.KnowledgeID || prev.Content != r.Content || prev.ContentRevision != r.ContentRevision || prev.KnowledgeTitle != r.KnowledgeTitle || prev.KnowledgeFilename != r.KnowledgeFilename) {
				byID[r.ID] = nil
				partial = true
			}
			continue
		}
		byID[r.ID] = r
		candidates = append(candidates, r)
	}
	for _, r := range candidates {
		if byID[r.ID] == nil {
			continue
		}
		kb := r.KnowledgeBaseID
		g := groups[kb]
		if g == nil {
			g = &group{}
			seenFields[kb] = map[extensionbridge.SourceInput]bool{}
			groups[kb] = g
			order = append(order, kb)
		}
		g.names = append(g.names, r.KnowledgeTitle, r.KnowledgeFilename)
		for _, f := range []struct {
			chunk, field string
			value        any
		}{{r.ID, "content", r.Content}, {r.ID, "content_revision", r.ContentRevision}, {"", "title", r.KnowledgeTitle}, {"", "file_name", r.KnowledgeFilename}} {
			if f.chunk == "" && f.value == "" {
				continue
			} // no header value will be emitted
			in := extensionbridge.SourceInput{DocumentID: r.KnowledgeID, ChunkID: f.chunk, Field: f.field, ValueHash: extensionbridge.SourceFieldHash(f.value)}
			if !seenFields[kb][in] {
				g.inputs = append(g.inputs, in)
				seenFields[kb][in] = true
			}
		}
	}
	out := &CheckedKnowledge{Status: "checked_no_match"}
	var policies, corrections []string
	projectPending := false
	for _, kb := range order {
		g := groups[kb]
		v, err := check(extensionbridge.WithNamedDocumentCheck(ctx, query, question, g.names...), kb, g.inputs, query, question)
		if err != nil || !slices.Contains([]string{"checked_no_match", "applied", "project_required"}, v.Status) {
			partial = true
			continue
		}
		valid := true
		for _, i := range g.inputs {
			if v.Versions[i.DocumentID] == "" && !slices.Contains(v.OmittedAncillaryDocumentIDs, i.DocumentID) &&
				!(v.CurrentEvidence && (slices.Contains(v.CurrentDocumentIDs, i.DocumentID) || slices.Contains(v.UnavailableDocumentIDs, i.DocumentID))) {
				valid = false
				break
			}
		}
		if !valid {
			partial = true
			continue
		}
		g.checked = v
		if len(v.UnavailableDocumentIDs) > 0 {
			partial = true
		}
		// A version match is not permission to answer a project-dependent
		// question. Only independent, explicitly checked current rows have
		// no bound correction and can survive this library's project gate.
		if v.Status == "project_required" {
			projectPending = true
			g.ok = v.CurrentEvidence && len(v.CurrentDocumentIDs) > 0
			continue
		}
		if len(v.OmittedAncillaryDocumentIDs) > 0 {
			partial = true
			if out.omittedCardKB == nil {
				out.omittedCardKB = map[string]bool{}
			}
			out.omittedCardKB[kb] = !extensionbridge.ParentChecklist(question)
		}
		g.ok = true
		out.FeedbackSources = append(out.FeedbackSources, v.FeedbackSources...)
		if v.Status == "applied" {
			out.Status = "applied"
		}
		for _, p := range []string{v.AnnotationPolicy, v.DeadlinePolicy} {
			if p != "" && !slices.Contains(policies, p) {
				policies = append(policies, p)
			}
		}
		if v.CorrectionContent != "" {
			corrections = append(corrections, v.CorrectionContent)
		}
	}
	for doc := range summaryDocuments {
		g := groups[doc.kb]
		if g == nil || (g.checked.Versions[doc.doc] == "" && !slices.Contains(g.checked.OmittedAncillaryDocumentIDs, doc.doc) && !(g.checked.CurrentEvidence && slices.Contains(g.checked.CurrentDocumentIDs, doc.doc))) {
			partial = true
			break
		}
	}
	var rows []map[string]any
	for _, r := range candidates {
		if byID[r.ID] == nil {
			continue
		}
		g := groups[r.KnowledgeBaseID]
		if g == nil || !g.ok {
			continue
		}
		v := g.checked.Versions[r.KnowledgeID]
		if pin := r.Metadata["source_version_id"]; pin != "" && pin != v {
			partial = true
			continue
		}
		if g.checked.Status == "project_required" && v != "" {
			continue
		}
		metadata := map[string]string{"source_version_id": v}
		if v == "" {
			if !g.checked.CurrentEvidence || !slices.Contains(g.checked.CurrentDocumentIDs, r.KnowledgeID) {
				continue
			}
			metadata = map[string]string{"source_evidence_kind": "native_current"}
		}
		ref := &types.SearchResult{ChunkIndex: r.ChunkIndex, ID: r.ID, KnowledgeID: r.KnowledgeID, KnowledgeBaseID: r.KnowledgeBaseID, KnowledgeTitle: r.KnowledgeTitle, KnowledgeFilename: r.KnowledgeFilename, Content: r.Content, ChunkType: r.ChunkType, Score: r.Score, ContentRevision: r.ContentRevision, Metadata: metadata}
		for _, c := range g.checked.CorrectionItems {
			if v != "" && c.DocumentID == r.KnowledgeID && c.ChunkID == r.ID && c.VersionID == v {
				ref.CorrectionItems = append(ref.CorrectionItems, c)
			}
		}
		out.Refs = append(out.Refs, ref)
		rows = append(rows, map[string]any{"result_index": len(rows) + 1, "chunk_id": r.ID, "knowledge_id": r.KnowledgeID, "knowledge_base_id": r.KnowledgeBaseID, "knowledge_title": r.KnowledgeTitle, "content": r.Content, "chunk_type": r.ChunkType, "score": r.Score})
	}
	switch {
	case len(rows) == 0 && projectPending && !partial:
		out.Status = "project_required"
	case len(rows) == 0 && (partial || len(groups) > 0):
		out.Status = "unavailable"
	case partial || projectPending:
		out.Status = "partial_sources"
	}
	body, _ := json.Marshal(rows)
	if extensionbridge.ParentChecklist(question) {
		policies = append(policies, extensionbridge.ChecklistPolicy)
	}
	if projectPending && len(rows) > 0 {
		policies = append(policies, projectClarification)
	}
	out.Policy = strings.Join(policies, "\n")
	out.Correction = strings.Join(corrections, "\n")
	out.Result = &types.ToolResult{Success: true, Output: string(body), Data: map[string]any{"display_type": "search_results", "count": len(rows), "results": rows}}
	return out
}
