package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestMultiKBOrdinaryMissChecksPinnedCorrectionAtPrompt(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	t.Setenv("AGENTRAG_ATTACHMENT_ANSWER_KEY", "")
	for _, mode := range []string{"applied", "version_changed", "withdrawn", "project", "project-with-native-A"} {
		t.Run(mode, func(t *testing.T) {
			cm := &types.ChatManage{}
			cm.TenantID = 7
			cm.SessionID = "session"
			cm.Query = "Which deadline?"
			cm.SummaryConfig.ContextTemplate = "{{contexts}} {{query}}"
			cm.SearchTargets = types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}}
			ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "u", "s", "a", cm.SearchTargets)
			ctx = WithAnswerEvidence(ctx)
			m := answerEvidenceFrom(ctx)
			row := &types.SearchResult{ID: "chunk", KnowledgeID: "doc", KnowledgeBaseID: "B", Content: "original sentence", ChunkType: string(types.ChunkTypeText), Metadata: map[string]string{"source_version_id": "v1"}}
			ev := extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{"doc": "v1"}, CorrectionContent: "approved replacement", AnnotationPolicy: "replace the source clause", CorrectionItems: []types.CorrectionReference{{ID: "fb", Revision: 1, DocumentID: "doc", VersionID: "v1", ChunkID: "chunk"}}}
			m.reverse = extensionbridge.CorrectionEvidence{Rows: []*types.SearchResult{row}, Checked: []extensionbridge.EvidenceSliceResult{ev}, Status: "applied"}
			if mode == "project-with-native-A" {
				cm.MergeResult = []*types.SearchResult{{ID: "ac", KnowledgeID: "a", KnowledgeBaseID: "A", Content: "ordinary A policy", ChunkType: string(types.ChunkTypeText)}}
			}
			if strings.HasPrefix(mode, "project") {
				m.reverse = extensionbridge.CorrectionEvidence{ProjectRequired: true, ProjectKBs: []string{"B"}, Status: "project_required"}
			}
			p := &PluginIntoChatMessage{checkSlice: func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
				v := ev
				if mode == "version_changed" {
					v.Versions = map[string]string{"doc": "v2"}
				}
				if mode == "withdrawn" {
					v.Status = "checked_no_match"
					v.CorrectionItems = nil
					v.CorrectionContent = ""
				}
				return v, nil
			}}
			cnt := 0
			err := p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, func() *PluginError { cnt++; return nil })
			if mode != "applied" {
				if err == nil || cnt != 0 || len(cm.MergeResult) > 0 {
					t.Fatal("unusable pin entered answer", err, len(cm.MergeResult))
				}
				if strings.HasPrefix(mode, "project") && EvidenceFallback(ctx) != NeedProjectAnswer {
					t.Fatal("lost clarification")
				}
				return
			}
			if err != nil || cnt != 1 || len(cm.MergeResult) != 1 || len(cm.MergeResult[0].CorrectionItems) != 1 {
				t.Fatal("no checked original at prompt", err)
			}
			msgs, reg := prepareMessagesWithModelContext(ctx, cm)
			msgs = m.addGuidance(msgs, reg.ChunkHandle)
			var contents string
			for _, m := range msgs {
				contents += m.Content
			}
			if !strings.Contains(contents, "approved replacement") || !strings.Contains(contents, "original sentence") {
				t.Fatal("model missing checked correction or original")
			}
		})
	}
}
