package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestMultiKBOrdinaryOmitsUnversionedAncillaryOnly(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	cm := &types.ChatManage{}
	cm.TenantID = 7
	cm.Query = "which policy?"
	cm.SummaryConfig.ContextTemplate = "{{contexts}} {{query}}"
	cm.SearchTargets = types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}}
	ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "u", "s", "a", cm.SearchTargets)
	ctx = WithAnswerEvidence(ctx)
	for _, mode := range []string{"mixed", "forms", "project", "reject"} {
		t.Run(mode, func(t *testing.T) {
			cm.Query = "which policy?"
			if mode == "forms" {
				cm.Query = "需要填写哪些附件表格？"
			}
			cm.MergeResult = nil
			for _, d := range []string{"main", "child", "other"} {
				row := &types.SearchResult{ID: "c-" + d, KnowledgeBaseID: "A", KnowledgeID: d, KnowledgeTitle: d, Content: "original-" + d, ChunkType: string(types.ChunkTypeText)}
				cm.MergeResult = append(cm.MergeResult, row)
			}
			v := extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{"main": "v1", "other": "v2"}, OmittedAncillaryDocumentIDs: []string{"child"}, CorrectionContent: "FORMAL FIX", AnnotationPolicy: "per clause", CorrectionItems: []types.CorrectionReference{{ID: "f", Revision: 2, DocumentID: "main", ChunkID: "c-main", VersionID: "v1"}}}
			p := &PluginIntoChatMessage{checkSlice: func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
				if mode == "project" {
					v.Status = "project_required"
					v.CorrectionItems = nil
					v.CorrectionContent = ""
					v.AnnotationPolicy = ""
				}
				if mode == "reject" {
					return extensionbridge.EvidenceSliceResult{}, context.Canceled
				}
				return v, nil
			}}
			err := p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, func() *PluginError { return nil })
			m := answerEvidenceFrom(ctx)
			if mode != "mixed" && mode != "forms" {
				if err == nil || len(cm.MergeResult) > 0 || mode == "project" && m.status != "project_required" {
					t.Fatal("expected closed", err, m.status)
				}
				return
			}
			if (mode != "forms" && m.attachmentStates["A"] != extensionbridge.BoundAttachmentsPartial) || err != nil || m.status != "partial_sources" || len(cm.MergeResult) != 2 || cm.MergeResult[0].KnowledgeID != "main" || cm.MergeResult[1].KnowledgeID != "other" || len(cm.MergeResult[0].CorrectionItems) != 1 {
				t.Fatal("wrong surviving refs", err, m.status, len(cm.MergeResult))
			}
			msgs, reg := prepareMessagesWithModelContext(ctx, cm)
			msgs = m.addGuidance(msgs, reg.ChunkHandle)
			var body string
			for _, msg := range msgs {
				body += msg.Content
			}
			if mode == "forms" && !strings.Contains(body, "完整清单") {
				t.Fatal("missing list disclaimer")
			}
			if strings.Contains(body, "original-child") || !strings.Contains(body, "FORMAL FIX") {
				t.Fatal("model evidence/guidance incorrect")
			}
		})
	}
}
