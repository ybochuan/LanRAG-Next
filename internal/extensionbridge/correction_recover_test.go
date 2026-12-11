package extensionbridge

import (
	"github.com/Tencent/WeKnora/internal/types"
	"testing"
)

func TestRecoveryOnlyOnMissOrDerivedAndPinnedCorrectionSurvivesFinalCheck(t *testing.T) {
	row := &types.SearchResult{ID: "c", KnowledgeID: "d", KnowledgeBaseID: "k", Content: "original", ChunkType: string(types.ChunkTypeText), Metadata: map[string]string{"source_version_id": "v"}}
	ev := EvidenceSliceResult{Status: "applied", Versions: map[string]string{"d": "v"}, CorrectionContent: "approved", AnnotationPolicy: "respect", CorrectionItems: []types.CorrectionReference{{ID: "fb", VersionID: "v", DocumentID: "d", ChunkID: "c", Revision: 3}}}
	out := CorrectionEvidence{Rows: []*types.SearchResult{row}, Checked: []EvidenceSliceResult{ev}}
	fields := []SourceInput{{DocumentID: "d", ChunkID: "c", Field: "content", ValueHash: SourceFieldHash("original")}}
	if !out.AllowsFinalSlice("k", fields, ev) {
		t.Fatal("fresh approved pin rejected")
	}
	changed := ev
	changed.CorrectionItems = nil
	if out.AllowsFinalSlice("k", fields, changed) {
		t.Fatal("revoked annotation accepted as original")
	}
	changed = ev
	changed.Versions = map[string]string{"d": "v2"}
	if out.AllowsFinalSlice("k", fields, changed) {
		t.Fatal("newer version with identical content accepted")
	}
	if _, ok := CorrectionMissLibraries([]*types.SearchResult{row}); ok {
		t.Fatal("should not search when native text exists")
	}
	if ids, ok := CorrectionMissLibraries(nil); !ok || len(ids) != 0 {
		t.Fatal("missing fallback")
	}
	derived := &types.SearchResult{KnowledgeBaseID: "one", ChunkType: string(types.ChunkTypeSummary)}
	if ids, ok := CorrectionMissLibraries([]*types.SearchResult{derived}); !ok || len(ids) != 1 || ids[0] != "one" {
		t.Fatal("insufficient native hit was widened")
	}
}
