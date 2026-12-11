package tools

import (
	"context"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestCheckedAgentNativeMissRecoversOnlyApprovedOriginal(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	for _, mode := range []string{"applied", "changed", "project", "project-with-native-A", "denied"} {
		t.Run(mode, func(t *testing.T) {
			ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledge, KnowledgeIDs: []string{"b"}, KnowledgeBaseID: "B", TenantID: 7}}
			ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", ts)
			kbSvc := &stubKnowledgeBaseService{}
			if mode == "project-with-native-A" {
				kbSvc.results = []*types.SearchResult{checkedRow("A", "main", "ac", "unrelated native policy").SearchResult}
			}
			search := NewSearchKnowledgeTool(kbSvc, nil, nil, ts, nil, &config.Config{Conversation: &config.ConversationConfig{}})
			n := 0
			row := checkedRow("B", "b", "bc", "ORIGINAL-ONLY").SearchResult
			row.Metadata = map[string]string{"source_version_id": "v1"}
			ev := extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{"b": "v1"}, CorrectionContent: "APPROVED REVISION", AnnotationPolicy: "apply to matching clause", CorrectionItems: []types.CorrectionReference{{ID: "fb", Revision: 2, DocumentID: "b", VersionID: "v1", ChunkID: "bc"}}}
			search.recovery = func(ctx context.Context, actual types.SearchTargets, kbs []*types.KnowledgeBase, hits []string, q, question string) extensionbridge.CorrectionEvidence {
				n++
				if len(actual) != 2 || (mode != "project-with-native-A" && len(hits) != 0 || mode == "project-with-native-A" && (len(hits) < 1 || hits[0] != "B")) || q != "ask" || question != "original" {
					t.Fatal("native query or target scope lost")
				}
				if strings.HasPrefix(mode, "project") {
					return extensionbridge.CorrectionEvidence{Status: "project_required", ProjectRequired: true, ProjectKBs: []string{"B"}}
				}
				return extensionbridge.CorrectionEvidence{Status: "applied", Rows: []*types.SearchResult{row}, Checked: []extensionbridge.EvidenceSliceResult{ev}}
			}
			reg := NewToolRegistry()
			reg.RegisterTool(search)
			if mode == "denied" {
				reg.SetExecutionGuard(func(context.Context, types.Tool) error { return context.Canceled })
			}
			got, err := reg.searchCheckedKnowledge(ctx, "ask", "original", func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
				out := ev
				if mode == "changed" {
					out.Versions = map[string]string{"b": "v2"}
				}
				return out, nil
			})
			if mode == "denied" {
				if err == nil || n != 0 {
					t.Fatal("tool guard bypass")
				}
				return
			}
			if err != nil || got == nil || n != 1 {
				t.Fatal("reverse not reached once", err, n)
			}
			if mode == "applied" {
				if len(got.Refs) != 1 || len(got.Refs[0].CorrectionItems) != 1 || !strings.Contains(got.Result.Output, "ORIGINAL-ONLY") || got.Correction != "APPROVED REVISION" {
					t.Fatal("lost citation or correction", got)
				}
				return
			}
			if len(got.Refs) != 0 || strings.Contains(got.Result.Output, "ORIGINAL-ONLY") || got.Correction != "" {
				t.Fatal("unapproved original reused")
			}
			if strings.HasPrefix(mode, "project") && got.Status != "project_required" {
				t.Fatal(got.Status)
			}
		})
	}
}
