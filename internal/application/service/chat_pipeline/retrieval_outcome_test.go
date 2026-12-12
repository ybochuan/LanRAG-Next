package chatpipeline

import (
	"context"
	"fmt"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"testing"
	"time"
)

func TestBoundedEvidencePrefersDirectAndPinnedRows(t *testing.T) {
	var rows []*types.SearchResult
	for i := 0; i < 82; i++ {
		doc := "old"
		if i >= 47 {
			doc = "current"
		}
		rows = append(rows, &types.SearchResult{ID: fmt.Sprintf("p%02d", i), KnowledgeID: doc, KnowledgeBaseID: "kb"})
	}
	ready := boundedEvidenceForSlice(rows, evidenceSlicePriority([]*types.SearchResult{rows[81], rows[46]}, []*types.SearchResult{rows[77]}))
	if len(ready) != 64 {
		t.Fatalf("len=%d, want 64", len(ready))
	}
	for _, i := range []int{81, 46, 77} {
		ok := false
		for _, r := range ready {
			ok = ok || r == rows[i]
		}
		if !ok {
			t.Fatalf("direct or pinned row dropped index=%d", i)
		}
	}
	for i, r := range rows {
		r.KnowledgeID = fmt.Sprintf("d%02d", i)
	}
	if n := len(boundedEvidenceForSlice(rows, nil)); n != 32 {
		t.Fatalf("documents=%d, want 32", n)
	}
	small := rows[:5]
	out := boundedEvidenceForSlice(small, evidenceSlicePriority([]*types.SearchResult{rows[4]}, nil))
	for i, r := range small {
		if out[i] != r {
			t.Fatalf("in-budget order changed")
		}
	}
}

func TestRetrievalResultsKeepCausesSeparate(t *testing.T) {
	for _, s := range []struct {
		name   string
		embed  bool
		err    *PluginError
		want   string
		rerank types.RerankOutcome
	}{
		{"nothing", false, ErrSearchNothing, "no_matches", ""},
		{"degraded embedding", true, ErrSearchNothing, "embedding_unavailable", ""},
		{"verified failure", false, ErrNoVerifiedAnswer, "evidence_unverified", ""},
		{"explicit budget failure", false, ErrEvidenceBudget, "evidence_budget", ""},
		{"degraded rerank", false, ErrNoVerifiedAnswer, "reranker_unavailable", types.RerankOutcomeModelError},
	} {
		t.Run(s.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), answerEvidenceKey{}, &answerEvidence{embeddingUnavailable: s.embed})
			bus := &recordingEventBus{}
			cm := &types.ChatManage{PipelineContext: types.PipelineContext{EventBus: bus}}
			if s.rerank != "" {
				cm.RerankDiagnostics = &types.RerankDiagnostics{Outcome: s.rerank}
			}
			progress := BeginRetrievalProgress(ctx, cm)
			EndRetrievalProgress(ctx, cm, progress, time.Now(), s.err)
			out := bus.events[1].Data.(event.AgentToolResultData)
			if got := out.Data["retrieval_issue"]; got != s.want {
				t.Fatalf("issue = %v, want %s", got, s.want)
			}
		})
	}
}

func TestEvidenceBudgetKeepsVerifiedRowsAndStillBlocksUnverified(t *testing.T) {
	mk := func() []*types.SearchResult {
		rows := make([]*types.SearchResult, 0, 82)
		for i := 0; i < 82; i++ {
			d := "old"
			if i >= 47 {
				d = "current"
			}
			rows = append(rows, &types.SearchResult{ID: fmt.Sprintf("p%02d", i), KnowledgeID: d, KnowledgeBaseID: "kb", KnowledgeTitle: d, Content: fmt.Sprintf("native-body-%02d", i)})
		}
		return rows
	}
	for _, mode := range []string{"verified", "wrong-version", "project-required"} {
		t.Run(mode, func(t *testing.T) {
			rows := mk()
			cm := &types.ChatManage{
				PipelineRequest: types.PipelineRequest{TenantID: 1, SearchTargets: types.SearchTargets{{TenantID: 1, KnowledgeBaseID: "kb", Type: types.SearchTargetTypeKnowledgeBase}}},
				PipelineState:   types.PipelineState{MergeResult: rows, RerankResult: []*types.SearchResult{rows[81]}},
			}
			cm.Query = "How are records transferred?"
			m := new(answerEvidence)
			requests := 0
			err := m.filter(context.Background(), cm, func(_ context.Context, kb string, inputs []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				requests++
				n := 0
				found := false
				for _, x := range inputs {
					if x.Field == "content" {
						n++
						found = found || x.ChunkID == "p81"
					}
				}
				if n != 64 || !found || kb != "kb" {
					t.Fatalf("passed incorrect check request count=%d direct=%v", n, found)
				}
				if mode == "project-required" {
					return extensionbridge.EvidenceSliceResult{Status: "project_required"}, nil
				}
				vs := map[string]string{"old": "v-old", "current": "v-current"}
				if mode == "wrong-version" {
					delete(vs, "current")
				}
				return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: vs}, nil
			})
			if requests != 1 {
				t.Fatalf("requests=%d", requests)
			}
			if mode == "verified" {
				if err != nil || len(cm.MergeResult) != 64 || m.trimmed != 18 {
					t.Fatalf("err=%v rows=%d cut=%d", err, len(cm.MergeResult), m.trimmed)
				}
			} else if err == nil || len(cm.MergeResult) > 0 {
				t.Fatalf("did not fail closed: %v", err)
			}
		})
	}
}
