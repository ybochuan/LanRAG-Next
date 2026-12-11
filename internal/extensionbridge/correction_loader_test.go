package extensionbridge

import (
	"context"
	"errors"
	"github.com/Tencent/WeKnora/internal/types"
	"testing"
)

func TestCorrectionLoaderReadsPinAndRequiresFreshGovernance(t *testing.T) {
	targets := types.SearchTargets{&types.SearchTarget{Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "kb", TenantID: 7, KnowledgeIDs: []string{"doc"}}}
	ctx := withMultiKBEvidence(context.Background(), "u", "s", "a", targets)
	for _, tc := range []struct {
		mode, status      string
		accepted, project bool
	}{
		{"ok", "applied", true, false}, {"changed bytes", "partial", false, false}, {"same bytes new version", "partial", false, false}, {"expired", "no_match", false, false}, {"no candidate", "no_match", false, false}, {"offline", "unavailable", false, false}, {"revoked", "partial", false, false}, {"needs project", "project_required", false, true}, {"false project hint", "applied", true, false},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			body := "authorized original paragraph"
			var reads int
			reader := CorrectionNativeReader{
				GetDocument: func(context.Context, uint64, string) (*types.Knowledge, error) {
					reads++
					return &types.Knowledge{ID: "doc", KnowledgeBaseID: "kb", TenantID: 7, EnableStatus: "enabled", ParseStatus: types.ParseStatusCompleted}, nil
				},
				GetChunk: func(context.Context, uint64, string) (*types.Chunk, error) {
					s := body
					if tc.mode == "changed bytes" {
						s += "x"
					}
					return &types.Chunk{ID: "chunk", KnowledgeID: "doc", KnowledgeBaseID: "kb", TenantID: 7, IsEnabled: true, ChunkType: types.ChunkTypeText, Content: s}, nil
				},
				PermitDocuments: func(context.Context, uint64, string, []string) (map[string]bool, error) {
					return map[string]bool{"doc": tc.mode != "revoked"}, nil
				}}
			discover := func(ctx context.Context, tenant uint64, kb string, ids []string, whole bool, q, original string) (CorrectionPinPage, error) {
				if whole || len(ids) != 1 || ids[0] != "doc" {
					t.Fatal("expanded scope")
				}
				if tc.mode == "offline" {
					return CorrectionPinPage{}, errors.New("unavailable")
				}
				if tc.mode == "no candidate" {
					return CorrectionPinPage{}, nil
				}
				return CorrectionPinPage{Pins: []CorrectionPin{{CorrectionSource: CorrectionSource{"doc", "chunk", SourceHash([]byte(body))}, VersionID: "v1", ProjectRequired: tc.mode == "false project hint" || tc.mode == "needs project"}}}, nil
			}
			check := func(ctx context.Context, kb string, in []SourceInput, q, original string) (EvidenceSliceResult, error) {
				if len(in) != 2 || in[0].ValueHash != SourceFieldHash(body) {
					t.Fatal("check did not receive native content")
				}
				v := "v1"
				if tc.mode == "same bytes new version" {
					v = "v2"
				}
				r := EvidenceSliceResult{Status: "applied", Versions: map[string]string{"doc": v}, CorrectionItems: []types.CorrectionReference{{ID: "approved", Revision: 2, DocumentID: "doc", VersionID: v, ChunkID: "chunk"}}, CorrectionContent: "approved corrected text", AnnotationPolicy: "apply only to the bound clause"}
				if tc.mode == "needs project" || tc.mode == "expired" {
					r.Status = "project_required"
					if tc.mode == "expired" {
						r.Status = "checked_no_match"
					}
					r.CorrectionItems = nil
					r.CorrectionContent = ""
					r.AnnotationPolicy = ""
				}
				return r, nil
			}
			got := loadCorrectionEvidence(ctx, targets, nil, "query", "original", reader, discover, check)
			if got.Status != tc.status || (len(got.Rows) > 0) != tc.accepted || got.ProjectRequired != tc.project || len(got.Rows) != len(got.Checked) {
				t.Fatalf("got %#v", got)
			}
			if tc.accepted && (got.Rows[0].Content != body || got.Rows[0].Metadata["source_version_id"] != "v1" || got.Checked[0].CorrectionContent != "approved corrected text") {
				t.Fatal("lost original, version or governance")
			}
			if tc.mode == "revoked" && reads != 0 {
				t.Fatal("read revoked document")
			}
		})
	}
}
