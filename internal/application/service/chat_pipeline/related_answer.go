package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
)

type relatedExpander func(context.Context, []extensionbridge.RelatedAnchor, string, string, extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion

func (m *answerEvidence) related(ctx context.Context, cm *types.ChatManage, read extensionbridge.RelatedBodyReader, expand relatedExpander) error {
	if read == nil || len(cm.MergeResult) == 0 {
		return nil
	}
	var anchors []extensionbridge.RelatedAnchor
	for _, r := range cm.MergeResult {
		if v := m.attachmentPins[r.KnowledgeBaseID][r.KnowledgeID]; v != "" {
			anchors = append(anchors, extensionbridge.RelatedAnchor{KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.KnowledgeID, VersionID: v})
		}
	}
	x := expand(extensionbridge.WithRelatedDocumentFence(ctx, cm.KnowledgeIDs), anchors, correctionQuery(cm), cm.Query, read)
	m.relatedStatus = x.Status
	if x.ProjectRequired {
		m.status = "project_required"
		m.slices = nil
		m.attachmentPins = nil
		cm.MergeResult = nil
		return ErrNoVerifiedAnswer.Err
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
	for _, s := range sources {
		for _, r := range s.Rows {
			m.relatedLabels = append(m.relatedLabels, struct{ chunk, kind string }{r.ID, s.Kind})
		}
	}
	if skipped || x.Status == "partial" || x.Status == "unavailable" {
		m.status = "partial_sources"
	}
	return nil
}
