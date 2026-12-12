package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"strings"
	"testing"
)

func TestRelatedAnswerKeepsMainRankAndCitesSupplementSeparately(t *testing.T) {
	primary := &types.SearchResult{ID: "main", KnowledgeID: "p", KnowledgeBaseID: "A", Score: .4}
	body := &types.SearchResult{ID: "sup", KnowledgeID: "s", KnowledgeBaseID: "B", Content: "supplement body"}
	m := &answerEvidence{status: "checked_no_match", attachmentPins: map[string]map[string]string{"A": {"p": "vp"}}}
	cm := &types.ChatManage{}
	cm.MergeResult = []*types.SearchResult{primary}
	noop := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
		return nil, false, nil
	}
	expand := func(_ context.Context, a []extensionbridge.RelatedHit, _, _ string, _ extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion {
		if len(a) != 1 || a[0].VersionID != "vp" {
			t.Fatal(a)
		}
		return extensionbridge.RelatedExpansion{Status: "checked", Sources: []extensionbridge.RelatedSource{{Target: extensionbridge.RelatedAnchor{KnowledgeBaseID: "B", DocumentID: "s", VersionID: "vs"}, Kind: "supplement", Rows: []*types.SearchResult{body}, Check: extensionbridge.EvidenceSliceResult{Status: "applied", CorrectionContent: "reviewed correction"}}}}
	}
	if err := m.related(t.Context(), cm, noop, expand); err != nil || len(cm.MergeResult) != 2 || cm.MergeResult[0] != primary || cm.MergeResult[1].Metadata["source_version_id"] != "vs" || m.status != "applied" {
		t.Fatal(err, m, cm.MergeResult)
	}
	msgs := m.addGuidance([]chat.Message{{Role: "system"}, {Role: "user"}}, func(s string) string { return "REF-" + s })
	if !strings.Contains(msgs[0].Content, "REF-sup") || !strings.Contains(msgs[1].Content, "reviewed correction") {
		t.Fatal(msgs)
	}
	for _, state := range []string{"unavailable", "partial", "project_required"} {
		m.status = "checked_no_match"
		cm.MergeResult = []*types.SearchResult{primary}
		e := m.related(t.Context(), cm, noop, func(context.Context, []extensionbridge.RelatedHit, string, string, extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion {
			return extensionbridge.RelatedExpansion{Status: state, ProjectRequired: state == "project_required"}
		})
		if state == "project_required" {
			if e == nil || len(cm.MergeResult) != 0 || m.status != state {
				t.Fatal(e, m)
			}
		} else if e != nil || len(cm.MergeResult) != 1 || cm.MergeResult[0] != primary || m.status != "partial_sources" {
			t.Fatal(e, m)
		}
	}
}
