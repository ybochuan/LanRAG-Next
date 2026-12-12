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

type checkedSearchKey struct{}
type checkedSearchRequest struct {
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
	return t.searchWithCheckedRelated(ctx, query, question, extensionbridge.CheckNativeEvidenceSlice, true)
}

func (t *ToolRegistry) searchCheckedKnowledge(ctx context.Context, query, question string, check sliceChecker) (*CheckedKnowledge, error) {
	return t.searchWithCheckedRelated(ctx, query, question, check, false)
}
func (t *ToolRegistry) searchWithCheckedRelated(ctx context.Context, query, question string, check sliceChecker, relations bool) (*CheckedKnowledge, error) {
	req := &checkedSearchRequest{question: question, check: check, exploreRelated: relations}
	body, err := json.Marshal(SearchKnowledgeInput{Query: query})
	if err != nil {
		return nil, err
	}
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
		invalid bool
		checked extensionbridge.EvidenceSliceResult
		ok      bool
	}
	groups := map[string]*group{}
	chunkOwners := map[string]string{}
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
		g := groups[kb]
		if g == nil {
			g = &group{}
			seenFields[kb] = map[extensionbridge.SourceInput]bool{}
			groups[kb] = g
			order = append(order, kb)
		}
		if r.SearchResult.KnowledgeBaseID != kb || r.ID == "" || r.KnowledgeID == "" || r.ContentRewritten || len(r.CitationSources) != 0 || strings.TrimSpace(r.Content) == "" || r.ChunkType != string(types.ChunkTypeText) {
			g.invalid = true
			continue
		}
		// The native citation codec registers a single handle per chunk ID.
		// It cannot represent two different sources with the same chunk handle.
		if owner := chunkOwners[r.ID]; owner != "" && owner != kb {
			g.invalid = true
			groups[owner].invalid = true
			continue
		}
		chunkOwners[r.ID] = kb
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
		if g.invalid {
			partial = true
			continue
		}
		v, err := check(extensionbridge.WithNamedDocumentCheck(ctx, query, question, g.names...), kb, g.inputs, query, question)
		if err != nil || !slices.Contains([]string{"checked_no_match", "applied", "project_required"}, v.Status) {
			partial = true
			continue
		}
		valid := true
		for _, i := range g.inputs {
			if v.Versions[i.DocumentID] == "" && !slices.Contains(v.OmittedAncillaryDocumentIDs, i.DocumentID) {
				valid = false
				break
			}
		}
		if !valid {
			partial = true
			continue
		}
		g.checked = v
		// A version match is not permission to answer a project-dependent
		// question. Keep the verified identities for summary accounting only.
		if v.Status == "project_required" {
			projectPending = true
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
		if g == nil || (g.checked.Versions[doc.doc] == "" && !slices.Contains(g.checked.OmittedAncillaryDocumentIDs, doc.doc)) {
			partial = true
			break
		}
	}
	var rows []map[string]any
	for _, r := range final {
		if r == nil || r.SearchResult == nil || r.ChunkType == string(types.ChunkTypeSummary) {
			continue
		}
		g := groups[r.KnowledgeBaseID]
		if g == nil || !g.ok {
			continue
		}
		v := g.checked.Versions[r.KnowledgeID]
		if v == "" {
			continue
		}
		ref := &types.SearchResult{ChunkIndex: r.ChunkIndex, ID: r.ID, KnowledgeID: r.KnowledgeID, KnowledgeBaseID: r.KnowledgeBaseID, KnowledgeTitle: r.KnowledgeTitle, KnowledgeFilename: r.KnowledgeFilename, Content: r.Content, ChunkType: r.ChunkType, Score: r.Score, Metadata: map[string]string{"source_version_id": v}}
		for _, c := range g.checked.CorrectionItems {
			if c.DocumentID == r.KnowledgeID && c.ChunkID == r.ID && c.VersionID == v {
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
	out.Policy = strings.Join(policies, "\n")
	out.Correction = strings.Join(corrections, "\n")
	out.Result = &types.ToolResult{Success: true, Output: string(body), Data: map[string]any{"display_type": "search_results", "count": len(rows), "results": rows}}
	return out
}
