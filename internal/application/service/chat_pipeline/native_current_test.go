package chatpipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func quickCurrentTurn(t *testing.T, kbs ...string) (context.Context, *types.ChatManage) {
	t.Helper()
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
	t.Setenv("AGENTRAG_ATTACHMENT_ANSWER_KEY", "")
	cm := &types.ChatManage{}
	cm.Query = "上门服务应当何时办理？"
	cm.TenantID = 7
	cm.SessionID = "session"
	cm.SummaryConfig.ContextTemplate = "{{contexts}} {{query}}"
	for _, k := range kbs {
		cm.SearchTargets = append(cm.SearchTargets, &types.SearchTarget{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: k, TenantID: 7})
	}
	ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", cm.SearchTargets)
	return WithAnswerEvidence(ctx), cm
}

func quickRow(kb, doc string) *types.SearchResult {
	return &types.SearchResult{KnowledgeBaseID: kb, KnowledgeID: doc, ID: "chunk-" + doc, Content: "body-" + doc, ChunkType: types.ChunkTypeText, ContentRevision: 2}
}

func TestQuickCurrentNativeAnswerAndVisibleReferences(t *testing.T) {
	ctx, cm := quickCurrentTurn(t, "A", "B")
	retired, current, fixed := quickRow("A", "retired"), quickRow("A", "current"), quickRow("B", "fixed")
	retired.Content, current.Content, fixed.Content = "旧规需等一个月", "当日或次日办理", "特殊情况应报备"
	retired.Score, current.Score, fixed.Score = .99, .88, .75
	current.Metadata = map[string]string{"source_version_id": "bogus", "related_attachments": "stale"}
	cm.MergeResult = []*types.SearchResult{retired, current, fixed}
	calls := []string{}
	p := &PluginIntoChatMessage{checkSlice: func(_ context.Context, k string, in []extensionbridge.SourceInput, _, question string) (extensionbridge.EvidenceSliceResult, error) {
		calls = append(calls, k)
		require.Equal(t, cm.Query, question)
		if k == "A" {
			require.Contains(t, in, extensionbridge.SourceInput{DocumentID: "current", ChunkID: "chunk-current", Field: "content_revision", ValueHash: extensionbridge.SourceFieldHash(2)})
			return extensionbridge.EvidenceSliceResult{CurrentEvidence: true, Status: "checked_no_match", CurrentDocumentIDs: []string{"current"}, UnavailableDocumentIDs: []string{"retired"}}, nil
		}
		return extensionbridge.EvidenceSliceResult{CurrentEvidence: true, Status: "checked_no_match", Versions: map[string]string{"fixed": "v1"}}, nil
	}}
	bus := &syncEventBus{}
	cm.EventBus = bus
	next := func() *PluginError { return nil }
	require.Nil(t, p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, next))
	require.Equal(t, []string{"A", "B"}, calls)
	require.Len(t, cm.MergeResult, 2)
	require.Equal(t, "current", cm.MergeResult[0].KnowledgeID)
	require.Equal(t, map[string]string{"source_evidence_kind": "native_current"}, cm.MergeResult[0].Metadata)
	require.Equal(t, "v1", cm.MergeResult[1].Metadata["source_version_id"])
	require.Empty(t, answerEvidenceFrom(ctx).attachmentPins["A"])
	require.Equal(t, "partial_sources", answerEvidenceFrom(ctx).status)
	model := &controlledSourceChat{stream: make(chan types.StreamResponse, 1)}
	model.stream <- types.StreamResponse{ResponseType: types.ResponseTypeAnswer, Content: "ok", Done: true, FinishReason: "stop"}
	close(model.stream)
	require.Nil(t, (&PluginChatCompletionStream{modelService: &stubModelService{model: model}}).OnEvent(ctx, types.CHAT_COMPLETION_STREAM, cm, next))
	var provider strings.Builder
	for _, msg := range model.answerMessages {
		provider.WriteString(msg.Content)
	}
	require.Contains(t, provider.String(), current.Content)
	require.Contains(t, provider.String(), fixed.Content)
	require.NotContains(t, provider.String(), retired.Content)
	bus.mu.Lock()
	var citations []event.AgentReferencesData
	for _, e := range bus.events {
		if data, ok := e.Data.(event.AgentReferencesData); ok {
			citations = append(citations, data)
		}
	}
	bus.mu.Unlock()
	require.Len(t, citations, 1)
	require.Equal(t, cm.MergeResult, citations[0].References)
	altered := *cm.MergeResult[0]
	altered.ContentRevision++
	cm.MergeResult = []*types.SearchResult{&altered, cm.MergeResult[1]}
	require.False(t, canGenerateEvidenceAnswer(ctx, cm))
}

func TestQuickCurrentStrictWithoutOptInAndUntrackedSingle(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		ctx, cm := quickCurrentTurn(t, "A")
		require.NotNil(t, answerEvidenceFrom(ctx))
		cm.MergeResult = []*types.SearchResult{quickRow("A", "fresh")}
		p := &PluginIntoChatMessage{checkSlice: func(context.Context, string, []extensionbridge.SourceInput, string, string) (extensionbridge.EvidenceSliceResult, error) {
			return extensionbridge.EvidenceSliceResult{CurrentEvidence: enabled, Status: "checked_no_match", CurrentDocumentIDs: []string{"fresh"}}, nil
		}}
		err := p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, func() *PluginError { return nil })
		if !enabled {
			require.Same(t, ErrNoVerifiedAnswer, err)
			require.Empty(t, cm.MergeResult)
		} else {
			require.Nil(t, err)
			require.Equal(t, "native_current", cm.MergeResult[0].Metadata["source_evidence_kind"])
		}
	}
}

func TestQuickCurrentIsolatesOptionalCorrections(t *testing.T) {
	for _, mode := range []string{"withdrawn", "reverse-project", "direct-project", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cm := quickCurrentTurn(t, "A", "B")
			m := answerEvidenceFrom(ctx)
			cm.MergeResult = []*types.SearchResult{quickRow("A", "safe")}
			stale := quickRow("A", "stale")
			switch mode {
			case "withdrawn":
				stale.Metadata = map[string]string{"source_version_id": "v"}
				m.reverse = extensionbridge.CorrectionEvidence{Rows: []*types.SearchResult{stale}, Status: "applied"}
			case "reverse-project":
				m.reverse = extensionbridge.CorrectionEvidence{ProjectRequired: true, ProjectKBs: []string{"B"}, Status: "project_required"}
			case "direct-project":
				cm.MergeResult = append(cm.MergeResult, stale)
			case "ambiguous":
				duplicate := *stale
				duplicate.Content = "other"
				cm.MergeResult = append(cm.MergeResult, stale, &duplicate)
			}
			p := &PluginIntoChatMessage{checkSlice: func(_ context.Context, k string, in []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				v := extensionbridge.EvidenceSliceResult{CurrentEvidence: true, Status: "checked_no_match", CurrentDocumentIDs: []string{"safe"}}
				for _, f := range in {
					if f.DocumentID == "stale" {
						require.NotEqual(t, "ambiguous", mode)
						v.Versions = map[string]string{"stale": "v"}
						if mode == "direct-project" {
							v.Status = "project_required"
						}
					}
				}
				return v, nil
			}}
			require.Nil(t, p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, func() *PluginError { return nil }))
			require.Len(t, cm.MergeResult, 1)
			require.Equal(t, "safe", cm.MergeResult[0].KnowledgeID)
			require.NotContains(t, m.attachmentPins["A"], "stale")
			require.Equal(t, "partial_sources", m.status)
			require.NotContains(t, cm.UserContent, "body-stale")
			if strings.Contains(mode, "project") {
				require.Contains(t, m.addGuidance([]chat.Message{{Role: "system"}, {Role: "user"}}, nil)[0].Content, "项目")
			}
		})
	}
}

func TestQuickCurrentSupplementProjectOnlyWithholdsAffectedAnchor(t *testing.T) {
	ctx, cm := quickCurrentTurn(t, "A", "B")
	cm.MergeResult = []*types.SearchResult{quickRow("A", "impacted"), quickRow("A", "other"), quickRow("B", "current")}
	m := answerEvidenceFrom(ctx)
	require.NoError(t, m.filter(ctx, cm, func(_ context.Context, k string, _ []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
		if k == "B" {
			return extensionbridge.EvidenceSliceResult{CurrentEvidence: true, Status: "checked_no_match", CurrentDocumentIDs: []string{"current"}}, nil
		}
		return extensionbridge.EvidenceSliceResult{Status: "applied", Versions: map[string]string{"impacted": "v", "other": "v2"}, CorrectionContent: "stale-correction", CorrectionItems: []types.CorrectionReference{{DocumentID: "impacted", ChunkID: "chunk-impacted", VersionID: "v"}}}, nil
	}))
	read := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
		return nil, false, nil
	}
	require.NoError(t, m.related(ctx, cm, read, func(_ context.Context, h []extensionbridge.RelatedHit, _, _ string, _ extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion {
		require.Len(t, h, 2)
		return extensionbridge.RelatedExpansion{Status: "project_required", ProjectRequired: true, ProjectAnchors: []extensionbridge.RelatedAnchor{h[0].RelatedAnchor}}
	}))
	require.Len(t, cm.MergeResult, 2)
	require.Equal(t, "other", cm.MergeResult[0].KnowledgeID)
	require.Equal(t, "current", cm.MergeResult[1].KnowledgeID)
	require.NotContains(t, m.attachmentPins["A"], "impacted")
	msgs := m.addGuidance([]chat.Message{{Role: "system"}, {Role: "user"}}, nil)
	require.Contains(t, msgs[0].Content, "项目")
	require.NotContains(t, msgs[1].Content, "stale-correction")
}

func TestQuickCurrentKeepsOnlySelectedTextAndNoUntrustedContext(t *testing.T) {
	ctx, cm := quickCurrentTurn(t, "A", "B")
	cm.KnowledgeIDs = []string{"kept"}
	cm.MergeResult = []*types.SearchResult{quickRow("A", "kept"), quickRow("A", "other"), quickRow("B", "unselected")}
	cm.QuotedContext = "UNCHECKED-QUOTE"
	cm.MemoryPrompt = "UNCHECKED-MEMORY"
	cm.History = []*types.History{{Query: "prior", Answer: "UNCHECKED-ANSWER"}}
	p := &PluginIntoChatMessage{checkSlice: func(_ context.Context, k string, in []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
		require.Equal(t, "A", k)
		for _, f := range in {
			require.Equal(t, "kept", f.DocumentID)
		}
		return extensionbridge.EvidenceSliceResult{CurrentEvidence: true, Status: "checked_no_match", CurrentDocumentIDs: []string{"kept"}}, nil
	}}
	require.Nil(t, p.OnEvent(ctx, types.INTO_CHAT_MESSAGE, cm, func() *PluginError { return nil }))
	require.Len(t, cm.MergeResult, 1)
	require.Equal(t, "kept", cm.MergeResult[0].KnowledgeID)
	require.Equal(t, "partial_sources", answerEvidenceFrom(ctx).status)
	msgs, _ := prepareMessagesWithModelContext(ctx, cm)
	for _, msg := range msgs {
		require.NotContains(t, msg.Content, "UNCHECKED")
	}
}
