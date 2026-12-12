package chatpipeline

import (
	"context"
	"slices"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/modelcontext"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

type relatedExpander func(context.Context, []extensionbridge.RelatedHit, string, string, extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion

func (m *answerEvidence) related(ctx context.Context, cm *types.ChatManage, read extensionbridge.RelatedBodyReader, expand relatedExpander) error {
	if read == nil || len(cm.MergeResult) == 0 {
		return nil
	}
	var anchors []extensionbridge.RelatedHit
	for _, r := range cm.MergeResult {
		if v := m.attachmentPins[r.KnowledgeBaseID][r.KnowledgeID]; v != "" {
			anchors = append(anchors, extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.KnowledgeID, VersionID: v}, ChunkID: r.ID})
		}
	}
	x := expand(extensionbridge.WithRelatedDocumentFence(ctx, cm.KnowledgeIDs), anchors, correctionQuery(cm), cm.Query, read)
	m.relatedStatus = x.Status
	m.relationHints = nil
	if x.ProjectRequired {
		// Only the parent whose formal supplement needs a project is
		// suspended. Older expanders without attribution cannot distinguish
		// the affected pins; live, unpinned text was never sent to them.
		excluded := map[string]bool{}
		for _, hit := range anchors {
			if len(x.ProjectAnchors) == 0 || slices.Contains(x.ProjectAnchors, hit.RelatedAnchor) {
				excluded[hit.ChunkID] = true
			}
		}
		cm.MergeResult = retainAnswerRows(cm.MergeResult, m.slices, excluded)
		if len(cm.MergeResult) == 0 {
			m.status = "project_required"
			m.slices = nil
			m.attachmentPins = nil
			return ErrNoVerifiedAnswer.Err
		}
		m.needsProject = true
		m.status = "partial_sources"
		x.Sources = slices.DeleteFunc(x.Sources, func(s extensionbridge.RelatedSource) bool {
			return len(x.ProjectAnchors) == 0 || slices.Contains(x.ProjectAnchors, s.Anchor) ||
				slices.Contains(x.ProjectAnchors, s.Target) || m.attachmentPins[s.Anchor.KnowledgeBaseID][s.Anchor.DocumentID] != s.Anchor.VersionID
		})
		x.Hints = slices.DeleteFunc(x.Hints, func(h extensionbridge.RelatedHint) bool {
			return excluded[h.Source.ChunkID] || excluded[h.Target.ChunkID]
		})
	}
	sources, skipped := extensionbridge.AcceptedRelatedSources(cm.MergeResult, x)
	for _, s := range sources {
		cm.MergeResult = append(cm.MergeResult, s.Rows...)
		m.slices = append(m.slices, s.Check)
		if m.status == "checked_no_match" && s.Check.Status == "applied" {
			m.status = "applied"
		}
	}
	m.relatedLabels = nil
	m.relationHints = x.Hints
	for _, s := range sources {
		if s.Kind != "supplement" && s.Kind != "context" {
			continue
		}
		for _, r := range s.Rows {
			m.relatedLabels = append(m.relatedLabels, struct{ chunk, kind string }{r.ID, s.Kind})
		}
	}
	if skipped || x.Status == "partial" || x.Status == "unavailable" {
		m.status = "partial_sources"
	}
	return nil
}

// Render reviewed relationship facts only after the final source codec has
// exposed both exact texts. A missing clause must not suppress native answers.
func (m *answerEvidence) addProviderGuidance(msgs []chat.Message, reg *modelcontext.Registry) []chat.Message {
	if m == nil || len(msgs) < 2 {
		return msgs
	}
	if len(m.relationHints) == 0 {
		return m.addGuidance(msgs, reg.ChunkHandle)
	}
	var proof []types.FeedbackCitationAnchor
	for _, slice := range m.slices {
		proof = append(proof, slice.FeedbackSources...)
	}
	policy, data, partial := extensionbridge.RelatedGuidance(reg, msgs, proof, m.relationHints, false)
	msgs = m.addGuidance(msgs, reg.ChunkHandle)
	if partial {
		m.status = "partial_sources"
	}
	if data != "" {
		msgs[0].Content += "\n" + policy
		msgs[len(msgs)-1].Content += "\n\n" + data
	}
	return msgs
}
