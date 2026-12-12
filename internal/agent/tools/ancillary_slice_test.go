package tools

import (
	"context"
	"encoding/json"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestCheckedNativeAgentOmitsUnversionedAncillaryOnly(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	a := checkedRow("A", "main", "c1", "retained-first")
	a.Score = .98
	b := checkedRow("A", "child", "cb", "OMITTED-BODY")
	b.KnowledgeTitle = "OMITTED-TITLE"
	b.Score = .93
	c := checkedRow("A", "other", "c2", "retained-second")
	c.Score = .9
	for _, mode := range []string{"mixed", "forms", "project", "strict-failure"} {
		t.Run(mode, func(t *testing.T) {
			ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}}
			svc := &stubKnowledgeBaseService{results: []*types.SearchResult{c.SearchResult, b.SearchResult, a.SearchResult}}
			reg := NewToolRegistry()
			reg.RegisterTool(NewSearchKnowledgeTool(svc, nil, nil, ts, nil, &config.Config{Conversation: &config.ConversationConfig{}}))
			v := extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{"main": "v1", "other": "v2"}, OmittedAncillaryDocumentIDs: []string{"child"}, CorrectionContent: "retained-correction", AnnotationPolicy: "only the verified clause", CorrectionItems: []types.CorrectionReference{{ID: "f", Revision: 2, DocumentID: "main", ChunkID: "c1", VersionID: "v1"}}}
			if mode == "project" {
				v.Status = "project_required"
				v.CorrectionItems = nil
				v.CorrectionContent = ""
				v.AnnotationPolicy = ""
			}
			q := "q"
			if mode == "forms" {
				q = "需要填写哪些附件表格？"
			}
			answer, err := reg.searchCheckedKnowledge(t.Context(), q, q, func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
				if mode == "strict-failure" {
					return extensionbridge.EvidenceSliceResult{}, context.Canceled
				}
				return v, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(answer)
			if strings.Contains(string(raw), "OMITTED-") {
				t.Fatal("omitted source escaped")
			}
			if mode == "forms" {
				if len(answer.Refs) != 2 || !strings.Contains(answer.Policy, "完整清单") {
					t.Fatal("missing checked parent or list disclaimer")
				}
				return
			}
			if mode == "mixed" {
				if answer.AttachmentStates["A"] != extensionbridge.BoundAttachmentsPartial || len(answer.Refs) != 2 || answer.Refs[0].ID != "c1" || answer.Refs[1].ID != "c2" || answer.Status != "partial_sources" || answer.Correction != "retained-correction" || len(answer.Refs[0].CorrectionItems) != 1 {
					t.Fatal("wrong surviving refs/guidance", answer)
				}
			} else if len(answer.Refs) != 0 || mode == "project" && answer.Status != "project_required" {
				t.Fatal("expected fail closed", answer.Status)
			}
		})
	}
}
