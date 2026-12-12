package chatpipeline

import (
	"context"

	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

const NoVerifiedAnswer = "未能确认命中的原文当前可用，请核对文档状态或稍后重试。"
const NeedProjectAnswer = "请补充具体项目，再核对适用的勘误或补充规定。"

var ErrNoVerifiedAnswer = &PluginError{Err: errors.New("no verified evidence"), ErrorType: "no_verified_sources"}

type answerEvidenceKey struct{}
type answerEvidence struct {
	lateReverse func([]string) extensionbridge.CorrectionEvidence

	reverse extensionbridge.CorrectionEvidence

	relatedStatus string
	relationHints []extensionbridge.RelatedHint
	relatedLabels []struct{ chunk, kind string }

	status               string
	embeddingUnavailable bool
	trimmed              int
	promptBinding        string
	checklist            bool
	needsProject         bool
	contextOmitted       bool
	omittedCardKB        map[string]bool
	attachmentPins       map[string]map[string]string
	attachmentStates     map[string]extensionbridge.BoundAttachmentState
	slices               []extensionbridge.EvidenceSliceResult
}

// UsesAnswerEvidence keeps a successful single-library ledger on its existing
// path. A failed ledger may still have a resolved read-only native grant.
func UsesAnswerEvidence(ctx context.Context) bool {
	_, tracked := extensionbridge.SourceRunFromContext(ctx)
	return extensionbridge.MultiKBEvidenceEnabled(ctx) || !tracked && extensionbridge.CurrentEvidenceEnabled(ctx)
}

func WithAnswerEvidence(ctx context.Context) context.Context {
	if !UsesAnswerEvidence(ctx) {
		return ctx
	}
	return context.WithValue(ctx, answerEvidenceKey{}, new(answerEvidence))
}
func answerEvidenceFrom(ctx context.Context) *answerEvidence {
	v, _ := ctx.Value(answerEvidenceKey{}).(*answerEvidence)
	return v
}
func EvidenceFallback(ctx context.Context) string {
	if m := answerEvidenceFrom(ctx); m != nil && m.status == "project_required" {
		return NeedProjectAnswer
	}
	return NoVerifiedAnswer
}

// Take separately attributable native rows, never the concatenated context of a merge.
// Only hashed native text and its verified document identity are exposed downstream.
func evidenceRow(r *types.SearchResult) *types.SearchResult {
	if r == nil {
		return nil
	}
	// Embedded images and custom metadata are not independently verified here.
	// They need not prevent use of an otherwise verifiable native text chunk.
	base := *r
	// A native text child can retain a parent locator after citation expansion.
	// Drop only the locator on our copy. Rewritten bodies are still rejected,
	// and the slice verifier must match this child's own content and revision.
	if base.ChunkType == string(types.ChunkTypeText) {
		base.ParentChunkID = ""
	}
	base.ImageInfo = ""
	base.KnowledgeCustomMetadata = ""
	if !plainModelSource(&base) || r.ContentRewritten || r.Content == "" || strings.Contains(r.Content, "{{") {
		return nil
	}
	if strings.Contains(r.KnowledgeTitle, "{{") || strings.Contains(r.KnowledgeFilename, "{{") {
		return nil
	}
	return &types.SearchResult{ID: r.ID, KnowledgeID: r.KnowledgeID, KnowledgeBaseID: r.KnowledgeBaseID, Content: r.Content, ContentRevision: r.ContentRevision, KnowledgeTitle: r.KnowledgeTitle, KnowledgeFilename: r.KnowledgeFilename, Score: r.Score, ChunkIndex: r.ChunkIndex, ChunkType: r.ChunkType, MatchType: r.MatchType}
}

// Tie the exact render and visible references to this turn. A later plugin must
// not replace a verified row with a stale merge, or append unverified history.
func answerBinding(cm *types.ChatManage) string {
	// ContentRevision is deliberately not serialized into public references.
	revisions := make([]int, len(cm.MergeResult))
	for i, r := range cm.MergeResult {
		if r != nil {
			revisions[i] = r.ContentRevision
		}
	}
	return extensionbridge.SourceFieldHash(struct {
		Revisions       []int
		Messages        []chat.Message
		Rows, ModelRows []*types.SearchResult
		Rendered        string
	}{
		revisions, prepareMessagesWithHistory(cm), cm.MergeResult, pipelineModelRows(cm), cm.RenderedContexts,
	})
}
func canGenerateEvidenceAnswer(ctx context.Context, cm *types.ChatManage) bool {
	if !UsesAnswerEvidence(ctx) {
		return true
	}
	m := answerEvidenceFrom(ctx)
	if !cm.NeedsRetrieval() {
		return (m == nil || m.status == "") && len(cm.MergeResult) == 0 && cm.RenderedContexts == ""
	}
	return m != nil && m.status != "" && len(cm.MergeResult) > 0 && m.promptBinding != "" && m.promptBinding == answerBinding(cm)
}

type sliceChecker func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error)

func (m *answerEvidence) filter(ctx context.Context, cm *types.ChatManage, check sliceChecker) error {
	rev := m.reverse
	nativeCount := len(cm.MergeResult)
	ranked := slices.Concat(cm.MergeResult, rev.Rows)
	hits := cm.RerankResult
	if len(hits) == 0 {
		hits = cm.SearchResult
	}
	priority := evidenceSlicePriority(hits, m.reverse.Rows)
	cm.MergeResult = nil
	// Raw ranks and stale snapshots cannot supply references or progress after this boundary.
	cm.SearchResult = nil
	cm.RerankResult = nil
	cm.CorrectionCandidates = nil
	cm.Truncation = nil
	*m = answerEvidence{checklist: extensionbridge.ParentChecklist(cm.Query), embeddingUnavailable: m.embeddingUnavailable}
	if len(ranked) == 0 {
		return ErrNoVerifiedAnswer.Err
	}
	// A stale quote, assistant turn or uploaded context is not a source.
	// Isolate it instead of rejecting independently re-read native text.
	if !historyHasOnlyQuestions(ctx, cm.History) {
		cm.History = nil
		m.contextOmitted = true
	}
	if cm.MemoryPrompt != "" || len(cm.Images) > 0 || len(cm.ContextImages) > 0 || cm.ImageDescription != "" || len(cm.Attachments) > 0 || cm.QuotedContext != "" {
		m.contextOmitted = true
		cm.MemoryPrompt, cm.ImageDescription, cm.QuotedContext = "", "", ""
		cm.Images, cm.ContextImages, cm.ContextImageChunkIDs, cm.Attachments = nil, nil, nil, nil
	}
	var order []string
	groups := map[string][]*types.SearchResult{}
	var rows []*types.SearchResult
	type identity struct{ kb, doc string }
	ids := map[string]identity{}
	docOwner := map[string]string{}
	conflict := map[identity]bool{}
	reverseOnly := map[*types.SearchResult]bool{}
	invalid := m.contextOmitted || rev.Partial || rev.Status == "unavailable"
	unique := map[[3]string]*types.SearchResult{}
	for i, merged := range ranked {
		if merged == nil {
			invalid = true
			continue
		}
		sources := merged.CitationSources
		if len(sources) == 0 {
			sources = []*types.SearchResult{merged}
		}
		for _, source := range sources {
			r := evidenceRow(source)
			if r == nil || (len(cm.KnowledgeIDs) > 0 && !slices.Contains(cm.KnowledgeIDs, r.KnowledgeID)) {
				invalid = true
				continue
			}
			if _, ok := groups[r.KnowledgeBaseID]; !ok {
				order = append(order, r.KnowledgeBaseID)
				groups[r.KnowledgeBaseID] = nil
			}
			if old, ok := ids[r.ID]; ok && old != (identity{r.KnowledgeBaseID, r.KnowledgeID}) {
				if i >= nativeCount {
					invalid = true
					continue
				}
				conflict[old] = true
				conflict[identity{r.KnowledgeBaseID, r.KnowledgeID}] = true
			}
			ids[r.ID] = identity{r.KnowledgeBaseID, r.KnowledgeID}
			if old := docOwner[r.KnowledgeID]; old != "" && old != r.KnowledgeBaseID {
				if i >= nativeCount {
					invalid = true
					continue
				}
				conflict[identity{old, r.KnowledgeID}] = true
				conflict[identity{r.KnowledgeBaseID, r.KnowledgeID}] = true
			}
			docOwner[r.KnowledgeID] = r.KnowledgeBaseID
			key := [3]string{r.KnowledgeBaseID, r.KnowledgeID, r.ID}
			if old := unique[key]; old != nil {
				if old.Content != r.Content || old.ContentRevision != r.ContentRevision || old.KnowledgeTitle != r.KnowledgeTitle || old.KnowledgeFilename != r.KnowledgeFilename {
					if i >= nativeCount {
						invalid = true
						continue
					}
					conflict[identity{r.KnowledgeBaseID, r.KnowledgeID}] = true
				}
				continue
			}
			unique[key] = r
			reverseOnly[r] = i >= nativeCount
			groups[r.KnowledgeBaseID] = append(groups[r.KnowledgeBaseID], r)
			rows = append(rows, r)
		}
	}
	good := map[*types.SearchResult]bool{}
	project := rev.ProjectRequired
	applied := false
	budgetBlocked := false
	for _, kb := range order {
		group := groups[kb]
		group = slices.DeleteFunc(group, func(r *types.SearchResult) bool {
			bad := conflict[identity{kb, r.KnowledgeID}]
			invalid = invalid || bad
			return bad
		})
		if len(group) == 0 {
			continue
		}
		tenant := cm.SearchTargets.GetTenantIDForKB(kb)
		if tenant == 0 {
			tenant = cm.TenantID
		}
		var docs []string
		for _, r := range group {
			if !slices.Contains(docs, r.KnowledgeID) {
				docs = append(docs, r.KnowledgeID)
			}
		}
		permit, err := governedDocuments(ctx, tenant, []string{kb}, docs)
		if err != nil {
			invalid = true
			continue
		}
		var names []string
		var inputs []extensionbridge.SourceInput
		var allowed []*types.SearchResult
		seen := map[extensionbridge.SourceInput]bool{}
		for _, r := range group {
			if !permit[r.KnowledgeID] {
				invalid = true
				continue
			}
			allowed = append(allowed, r)
		}
		before := len(allowed)
		allowed = boundedEvidenceForSlice(allowed, priority)
		trimmed := before - len(allowed)
		for _, r := range allowed {
			names = append(names, r.KnowledgeTitle, r.KnowledgeFilename)
			add := func(field, chunk string, value any) {
				f := extensionbridge.SourceInput{DocumentID: r.KnowledgeID, ChunkID: chunk, Field: field, ValueHash: extensionbridge.SourceFieldHash(value)}
				if !seen[f] {
					inputs = append(inputs, f)
					seen[f] = true
				}
			}
			add("content", r.ID, r.Content)
			add("content_revision", r.ID, r.ContentRevision)
			if r.KnowledgeTitle != "" {
				add("title", "", r.KnowledgeTitle)
			}
			if r.KnowledgeFilename != "" {
				add("file_name", "", r.KnowledgeFilename)
			}
		}
		if len(allowed) == 0 {
			continue
		}
		// Strict intent comes from all permitted candidates, not just the truncated slice.
		if trimmed > 0 {
			names = names[:0]
			for _, r := range group {
				if permit[r.KnowledgeID] {
					names = append(names, r.KnowledgeTitle, r.KnowledgeFilename)
				}
			}
		}
		result, err := check(extensionbridge.WithNamedDocumentCheck(ctx, correctionQuery(cm), cm.Query, names...), kb, inputs, correctionQuery(cm), cm.Query)
		if err != nil {
			budgetBlocked = budgetBlocked || errors.Is(err, extensionbridge.ErrEvidenceSliceBudget)
			invalid = true
			continue
		}
		switch result.Status {
		case "project_required":
			project = true
		case "applied", "checked_no_match":
		default:
			invalid = true
			continue
		}
		if len(result.OmittedAncillaryDocumentIDs) > 0 {
			invalid = true
			if m.omittedCardKB == nil {
				m.omittedCardKB = map[string]bool{}
			}
			m.omittedCardKB[kb] = !m.checklist
			allowed = slices.DeleteFunc(allowed, func(r *types.SearchResult) bool {
				return slices.Contains(result.OmittedAncillaryDocumentIDs, r.KnowledgeID)
			})
		}
		// A strict legacy result must still cover every non-omitted document.
		// Only an explicit current result can attest a live, unpinned row.
		if !result.CurrentEvidence && result.Status != "project_required" && slices.ContainsFunc(allowed, func(r *types.SearchResult) bool { return result.Versions[r.KnowledgeID] == "" }) {
			invalid = true
			continue
		}
		needsProject := result.Status == "project_required" || slices.Contains(rev.ProjectKBs, kb) || (rev.ProjectRequired && len(rev.ProjectKBs) == 0)
		excluded := map[string]bool{}
		for _, r := range allowed {
			doc := r.KnowledgeID
			pinned := result.Versions[doc] != ""
			current := result.CurrentEvidence && slices.Contains(result.CurrentDocumentIDs, doc)
			if pinned == current || slices.Contains(result.UnavailableDocumentIDs, doc) || needsProject && pinned {
				excluded[r.ID] = true
				continue
			}
			// A withdrawn correction invalidates its reverse-only discovery,
			// never another passage independently found in the same library.
			if reverseOnly[r] {
				f := extensionbridge.SourceInput{DocumentID: doc, ChunkID: r.ID, Field: "content", ValueHash: extensionbridge.SourceFieldHash(r.Content)}
				if !pinned || !rev.AllowsFinalSlice(kb, []extensionbridge.SourceInput{f}, result) {
					excluded[r.ID] = true
				}
			}
		}
		if len(excluded) > 0 {
			invalid = true
			proof := []extensionbridge.EvidenceSliceResult{result}
			allowed = retainAnswerRows(allowed, proof, excluded)
			result = proof[0]
			if len(allowed) == 0 {
				continue
			}
		}
		m.trimmed += trimmed
		if trimmed > 0 {
			pipelineInfo(ctx, "EvidenceBudget", "trimmed", map[string]interface{}{"candidate_count": before, "sent_count": before - trimmed})
		}
		applied = applied || result.Status == "applied"
		m.slices = append(m.slices, result)
		if m.attachmentPins == nil {
			m.attachmentPins = map[string]map[string]string{}
		}
		m.attachmentPins[kb] = result.Versions
		for _, r := range allowed {
			if v := result.Versions[r.KnowledgeID]; v != "" {
				r.Metadata = map[string]string{"source_version_id": v}
			} else {
				r.Metadata = map[string]string{"source_evidence_kind": "native_current"}
			}
			good[r] = true
		}
		attachCorrectionReferences(allowed, result.CorrectionItems)
	}
	for _, r := range rows {
		if good[r] {
			cm.MergeResult = append(cm.MergeResult, r)
		}
	}
	if len(cm.MergeResult) == 0 {
		if budgetBlocked {
			return ErrEvidenceBudget.Err
		}
		if project {
			m.status = "project_required"
		}
		return ErrNoVerifiedAnswer.Err
	}
	m.needsProject = project
	switch {
	case invalid || project:
		m.status = "partial_sources"
	case applied:
		m.status = "applied"
	default:
		m.status = "checked_no_match"
	}
	return nil
}

// retainAnswerRows removes withdrawn sources and their proof, not a whole KB.
// CorrectionContent is one indivisible approved block: if a clause in it is
// withheld, never expose the prose or an uncorrected affected source.
func retainAnswerRows(rows []*types.SearchResult, proof []extensionbridge.EvidenceSliceResult, excluded map[string]bool) []*types.SearchResult {
	for i := range proof {
		s := &proof[i]
		if slices.ContainsFunc(s.CorrectionItems, func(item types.CorrectionReference) bool { return excluded[item.ChunkID] }) {
			for _, item := range s.CorrectionItems {
				excluded[item.ChunkID] = true
			}
			s.CorrectionItems, s.CorrectionContent, s.AnnotationPolicy = nil, "", ""
			s.Status = "checked_no_match"
		}
		s.FeedbackSources = slices.DeleteFunc(s.FeedbackSources, func(a types.FeedbackCitationAnchor) bool { return excluded[a.ChunkID] })
	}
	rows = slices.DeleteFunc(rows, func(r *types.SearchResult) bool { return excluded[r.ID] })
	kept := map[string]bool{}
	for _, r := range rows {
		kept[r.KnowledgeID] = true
	}
	for i := range proof {
		s := &proof[i]
		for doc := range s.Versions {
			if !kept[doc] {
				delete(s.Versions, doc)
				s.DeadlinePolicy = ""
			}
		}
		s.CurrentDocumentIDs = slices.DeleteFunc(s.CurrentDocumentIDs, func(id string) bool { return !kept[id] })
	}
	return rows
}

// Attachment display is separate from the body citations in MergeResult.
func (m *answerEvidence) attachments(ctx context.Context, cm *types.ChatManage) {
	groups := map[string][]*types.SearchResult{}
	for _, r := range cm.MergeResult {
		groups[r.KnowledgeBaseID] = append(groups[r.KnowledgeBaseID], r)
	}
	m.attachmentStates = map[string]extensionbridge.BoundAttachmentState{}
	ctx, cancel := context.WithTimeout(ctx, extensionbridge.BoundAttachmentBudget)
	defer cancel()
	for _, kb := range extensionbridge.OrderedAttachmentKBs(cm.MergeResult) {
		rows := groups[kb]
		if ctx.Err() != nil || m.omittedCardKB[kb] {
			m.attachmentStates[kb] = extensionbridge.BoundAttachmentsPartial
			continue
		}
		m.attachmentStates[kb] = extensionbridge.EnrichBoundAnswerAttachments(extensionbridge.WithChecklistCards(ctx, m.checklist), kb, m.attachmentPins[kb], rows, cm.SearchTargets)
	}
}

func (m *answerEvidence) addGuidance(msgs []chat.Message, handle func(string) string) []chat.Message {
	if m == nil || len(msgs) < 2 {
		return msgs
	}
	msgs = slices.Clone(msgs)
	if m.needsProject {
		msgs[0].Content += "\n只回答现有原文能独立支持的部分；涉及具体项目的结论须先询问项目，不能把一般规定当成该项目的结论。"
	}
	if m.contextOmitted {
		msgs[0].Content += "\n部分附加上下文未纳入本次核对。只使用本轮提供的知识库原文，不声称已核对引文、上传材料或旧回答。"
	}
	if m.checklist {
		msgs[0].Content += "\n" + extensionbridge.ChecklistPolicy
	}
	if m.trimmed > 0 {
		msgs[0].Content += "\n仅依据给出的已核对片段回答；相邻片段受核对数量限制有所省略，不要声称已穷尽资料。"
	}
	if len(m.relatedLabels) > 0 {
		msgs[0].Content += "\n" + extensionbridge.RelatedEvidencePolicy
		if handle != nil {
			for _, r := range m.relatedLabels {
				if h := handle(r.chunk); h != "" {
					msgs[0].Content += fmt.Sprintf("\n%s: %s", h, r.kind)
				}
			}
		}
	}
	for _, s := range m.slices {
		for _, policy := range []string{s.DeadlinePolicy, s.AnnotationPolicy} {
			if policy != "" {
				msgs[0].Content += "\n\n" + policy
			}
		}
		if s.CorrectionContent != "" {
			last := &msgs[len(msgs)-1]
			last.Content += "\n\n" + s.CorrectionContent
			if handle != nil {
				for i, item := range s.CorrectionItems {
					if label := handle(item.ChunkID); label != "" {
						last.Content += fmt.Sprintf("\n勘误 %d：%s", i+1, label)
					}
				}
			}
		}
	}
	return msgs
}
