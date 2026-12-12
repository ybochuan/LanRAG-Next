package chatpipeline

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestMultiKBAnswerBoundary(t *testing.T) {
	makeRow := func(k, d, c, body string) *types.SearchResult {
		return &types.SearchResult{KnowledgeBaseID: k, KnowledgeID: d, ID: c, Content: body, KnowledgeTitle: "title-" + body, KnowledgeDescription: "unchecked-description", Metadata: map[string]string{"related_attachments": "not-verified"}, Score: 0.9}
	}
	for _, mode := range []string{"all", "partial", "none", "project", "partial-project"} {
		t.Run(mode, func(t *testing.T) {
			a := makeRow("lib-a", "doc-a", "chunk-a", "ALLOWED-A")
			b := makeRow("lib-b", "doc-b", "chunk-b", "SECRET-B")
			a2 := makeRow("lib-a", "doc-a", "chunk-a2", "ALLOWED-A2")
			merged := *a
			merged.Content = "UNCHECKED-MERGE"
			merged.ContentRewritten = true
			merged.CitationSources = []*types.SearchResult{a}
			cm := &types.ChatManage{PipelineRequest: types.PipelineRequest{TenantID: 1, SearchTargets: types.SearchTargets{
				&types.SearchTarget{KnowledgeBaseID: "lib-a", TenantID: 1, Type: types.SearchTargetTypeKnowledgeBase}, &types.SearchTarget{KnowledgeBaseID: "lib-b", TenantID: 1, Type: types.SearchTargetTypeKnowledgeBase},
			}}, PipelineState: types.PipelineState{MergeResult: []*types.SearchResult{&merged, b, a2}}}
			cm.Query = "question"
			var calls []string
			m := new(answerEvidence)
			err := m.filter(context.Background(), cm, func(ctx context.Context, kb string, in []extensionbridge.SourceInput, q, question string) (extensionbridge.EvidenceSliceResult, error) {
				calls = append(calls, kb)
				require.Equal(t, "question", question)
				if mode == "none" || (kb == "lib-b" && mode == "partial") {
					return extensionbridge.EvidenceSliceResult{}, errors.New("unavailable")
				}
				if mode == "project" || (kb == "lib-b" && mode == "partial-project") {
					return extensionbridge.EvidenceSliceResult{Status: "project_required"}, nil
				}
				d := "doc-" + strings.TrimPrefix(kb, "lib-")
				result := extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{d: "v-" + d}}
				if kb == "lib-a" {
					result.Status = "applied"
					result.CorrectionContent = "CORRECTED-A"
					result.AnnotationPolicy = "APPLY"
					result.CorrectionItems = []types.CorrectionReference{{VersionID: "v-doc-a", DocumentID: d, ChunkID: "chunk-a"}}
				}
				return result, nil
			})
			require.Equal(t, []string{"lib-a", "lib-b"}, calls)
			if mode == "none" || mode == "project" {
				require.Error(t, err)
				require.Empty(t, cm.MergeResult)
				if mode == "project" {
					require.Equal(t, "project_required", m.status)
				}
				return
			}
			require.NoError(t, err)
			var ids []string
			for _, r := range cm.MergeResult {
				ids = append(ids, r.ID)
				require.Equal(t, map[string]string{"source_version_id": "v-" + r.KnowledgeID}, r.Metadata)
				require.Empty(t, r.KnowledgeDescription)
				require.NotContains(t, r.Content, "UNCHECKED-MERGE")
			}
			messages, reg := prepareMessagesWithModelContext(context.Background(), cm)
			messages = m.addGuidance(messages, reg.ChunkHandle)
			var provider string
			for _, msg := range messages {
				provider += msg.Content
			}
			require.Contains(t, provider, "ALLOWED-A")
			require.Contains(t, provider, "CORRECTED-A")
			require.NotContains(t, provider, "unchecked-description")
			if mode == "partial" || mode == "partial-project" {
				require.Equal(t, []string{"chunk-a", "chunk-a2"}, ids)
				require.NotContains(t, provider, "SECRET-B")
				require.Equal(t, "partial_sources", m.status)
			} else {
				require.Equal(t, []string{"chunk-a", "chunk-b", "chunk-a2"}, ids)
				require.Contains(t, provider, "SECRET-B")
				require.Equal(t, "applied", m.status)
			}
			require.Len(t, cm.MergeResult[0].CorrectionItems, 1)
		})
	}
}

func TestSingleKBHasNoMultiAnswerState(t *testing.T) {
	ctx := WithAnswerEvidence(context.Background())
	require.Nil(t, answerEvidenceFrom(ctx))
	msgs := []chat.Message{{Role: "user", Content: "native"}}
	require.Equal(t, msgs, (*answerEvidence)(nil).addGuidance(msgs, nil))
}

// Old enrichment is never carried across final answer binding.
func TestMultiKBAnswerAttachmentCardsAndFinalBinding(t *testing.T) {
	a := &types.SearchResult{ID: "ca", KnowledgeBaseID: "a", KnowledgeID: "parent", KnowledgeTitle: "Checked parent", Content: "parent content"}
	child := &types.SearchResult{ID: "cc", KnowledgeBaseID: "a", KnowledgeID: "child", KnowledgeTitle: "Checked attachment", KnowledgeFilename: "annex.pdf", Content: "child content"}
	a.Metadata = map[string]string{"related_attachments": `[{"knowledge_id":"child","knowledge_base_id":"a","parent_document_id":"parent","file_name":"annex.pdf","download_url":"/api/v1/knowledge/child/download","reference_excerpt":"UNCHECKED-HOOK-TEXT"},{"knowledge_id":"foreign","knowledge_base_id":"b","parent_document_id":"parent","file_name":"x.pdf","download_url":"/api/v1/knowledge/foreign/download"},{"knowledge_id":"sibling","knowledge_base_id":"a","parent_document_id":"parent","file_name":"y.pdf","download_url":"/api/v1/knowledge/sibling/download"}]`}
	cm := &types.ChatManage{}
	cm.Query = "Q"
	cm.UserContent = "original"
	cm.SearchTargets = types.SearchTargets{&types.SearchTarget{TenantID: 1, KnowledgeBaseID: "a", Type: types.SearchTargetTypeKnowledgeBase}, &types.SearchTarget{TenantID: 1, KnowledgeBaseID: "b", Type: types.SearchTargetTypeKnowledgeBase}}
	cm.MergeResult = []*types.SearchResult{a, child}
	m0 := &answerEvidence{}
	m0.attachments(t.Context(), cm)
	require.Empty(t, a.Metadata["related_attachments"])
	require.Equal(t, extensionbridge.BoundAttachmentsUnavailable, m0.attachmentStates["a"])
	ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", cm.SearchTargets)
	ctx = WithAnswerEvidence(ctx)
	m := answerEvidenceFrom(ctx)
	m.status = "partial_sources"
	m.promptBinding = answerBinding(cm)
	require.True(t, canGenerateEvidenceAnswer(ctx, cm))
	b := *child
	b.Content = "REINTRODUCED"
	cm.MergeResult[1] = &b
	require.False(t, canGenerateEvidenceAnswer(ctx, cm))
	require.Same(t, ErrNoVerifiedAnswer, (&PluginChatCompletionStream{}).OnEvent(ctx, types.CHAT_COMPLETION_STREAM, cm, nil))
	cm.MergeResult[1] = child
	cm.UserContent = "REINTRODUCED"
	require.False(t, canGenerateEvidenceAnswer(ctx, cm))
}

// Native per-document selections survive even if a merged DTO contains another original.
// Ambiguous document identities from different KBs cannot share a model citation handle.
func TestMultiKBAnswerExplicitScopeAndAmbiguousDocumentIdentity(t *testing.T) {
	row := func(k, d, c string) *types.SearchResult {
		return &types.SearchResult{KnowledgeBaseID: k, KnowledgeID: d, ID: c, Content: d}
	}
	for _, mode := range []string{"native_selection", "ambiguous_document"} {
		t.Run(mode, func(t *testing.T) {
			cm := &types.ChatManage{}
			cm.TenantID = 1
			cm.Query = "query"
			cm.Truncation = &types.RetrievalTruncation{Candidates: 999}
			cm.MergeResult = []*types.SearchResult{row("a", "doc", "chunk-a"), row("b", "other", "chunk-b")}
			cm.KnowledgeIDs = []string{"doc"}
			if mode == "ambiguous_document" {
				cm.MergeResult[1].KnowledgeID = "doc"
			}
			var calls []string
			m := new(answerEvidence)
			err := m.filter(t.Context(), cm, func(_ context.Context, k string, _ []extensionbridge.SourceInput, _, _ string) (extensionbridge.EvidenceSliceResult, error) {
				calls = append(calls, k)
				return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"doc": "version"}}, nil
			})
			require.Nil(t, cm.Truncation)
			if mode == "ambiguous_document" {
				require.Error(t, err)
				require.Empty(t, calls)
				require.Empty(t, cm.MergeResult)
			} else {
				require.NoError(t, err)
				require.Equal(t, []string{"a"}, calls)
				require.Len(t, cm.MergeResult, 1)
			}
		})
	}
}
