package extensionbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/modelcontext"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestSelectedDocumentFeedbackSource(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", strings.Repeat("k", 32))
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("x", 32))
	old := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = old })
	const text = "Main <clause> & amount"
	for _, tc := range []struct {
		name       string
		agent, pin bool
		checks     int
	}{
		{"ordinary", false, true, 1}, {"agent", true, true, 1}, {"other-file", false, false, 0}, {"whole-kb", false, false, 0},
		{"tag", false, false, 0}, {"summary-only", true, false, 0}, {"unverified", false, false, 1}, {"project", true, false, 1},
		{"truncated", true, false, 1}, {"rewritten", false, false, 0}, {"wrong-receipt", true, false, 1}, {"stale", false, false, 1},
		{"agent-unavailable", true, false, 1}, {"physical-tag", true, false, 0}, {"multiple-docs", false, false, 0},
		{"foreign-tenant", false, false, 0}, {"changed-body", true, false, 1}, {"wrong-version-correction", false, false, 1},
		{"cancel", false, false, 0}, {"different-run", true, false, 1}, {"history", true, false, 1}, {"uncited", true, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := 0
			target := &types.SearchTarget{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "kb-a", KnowledgeIDs: []string{"doc-a"}}
			if tc.name == "whole-kb" {
				target.Type = types.SearchTargetTypeKnowledgeBase
				target.KnowledgeIDs = nil
			}
			if tc.name == "tag" {
				target.ScopeTagIDs = []string{"tag"}
			}
			switch tc.name {
			case "physical-tag":
				target.TagIDs = []string{"chunk-tag"}
			case "multiple-docs":
				target.KnowledgeIDs = append(target.KnowledgeIDs, "doc-b")
			case "foreign-tenant":
				target.TenantID = 8
			}
			sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(req *http.Request) (*http.Response, error) {
				var q sourceRequest
				require.NoError(t, json.NewDecoder(req.Body).Decode(&q))
				var data any
				switch req.URL.Path {
				case "/provenance/runs/begin":
					data = SourceRunHandle{Scope: q.Scope, RunID: "run", Capability: strings.Repeat("b", 64)}
				case evidenceSlicePath:
					checks++
					require.Equal(t, []relatedGrant{{KB: "kb-a", Docs: []string{"doc-a"}}}, q.Slice.Grants)
					require.ElementsMatch(t, []SourceInput{
						{DocumentID: "doc-a", ChunkID: "3ff22567-fd9a-4de5-afb1-30a874556799", Field: "content", ValueHash: SourceFieldHash(text)},
						{DocumentID: "doc-a", ChunkID: "3ff22567-fd9a-4de5-afb1-30a874556799", Field: "content_revision", ValueHash: SourceFieldHash(3)},
						{DocumentID: "doc-a", Field: "title", ValueHash: SourceFieldHash("Title")},
					}, q.Slice.Inputs)
					if tc.name == "unverified" || tc.name == "agent-unavailable" {
						return nil, ErrUnattributed
					}
					status := "checked_no_match"
					if tc.name == "project" {
						status = "project_required"
					}
					data = EvidenceSliceResult{Status: status, Versions: map[string]string{"doc-a": "v-a"}}
				default:
					t.Fatalf("unexpected endpoint %s", req.URL.Path)
				}
				b, _ := json.Marshal(map[string]any{"success": true, "scope": q.Scope, "request_id": q.RequestID, "data": data})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b))), Header: make(http.Header)}, nil
			})}
			ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
			ctx, err := BeginSourceRunForTargets(ctx, "user", "session", "attempt", types.SearchTargets{target})
			require.NoError(t, err)
			require.False(t, MultiKBEvidenceEnabled(ctx))
			ctx = WithCorrectionQuery(ctx, "query", "question")
			if tc.name == "cancel" {
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			}
			original := map[string]string{"original": "yes"}
			if tc.name == "stale" {
				original["source_version_id"] = "v-old"
			}
			row := &types.SearchResult{ID: "3ff22567-fd9a-4de5-afb1-30a874556799", KnowledgeID: "doc-a", KnowledgeBaseID: "kb-a", KnowledgeTitle: "Title", Content: text, ChunkType: "text", ContentRevision: 3, Metadata: original}
			summary := &types.SearchResult{ID: "3ff22567-fd9a-4de5-afb1-30a874556798", KnowledgeID: "doc-a", KnowledgeBaseID: "kb-a", Content: "summary", ChunkType: string(types.ChunkTypeSummary)}
			if tc.name == "other-file" {
				row.KnowledgeID = "doc-b"
			}
			if tc.name == "rewritten" {
				row.ContentRewritten = true
			}
			rows := []*types.SearchResult{row, summary}
			if tc.name == "summary-only" {
				rows = rows[1:]
			}
			reg := modelcontext.NewRegistry(true)
			body := reg.ModelToolResultForTool("search_knowledge", &types.ToolResult{Success: true, Data: map[string]any{"display_type": "search_results", "results": []map[string]any{
				{"chunk_id": "3ff22567-fd9a-4de5-afb1-30a874556799", "knowledge_id": "doc-a", "knowledge_base_id": "kb-a", "knowledge_title": "Title", "chunk_index": 1, "content": text, "chunk_type": "text"},
				{"chunk_id": "3ff22567-fd9a-4de5-afb1-30a874556798", "knowledge_id": "doc-a", "knowledge_base_id": "kb-a", "knowledge_title": "Title", "chunk_index": 2, "content": "summary", "chunk_type": "summary"},
			}}})
			message := chat.Message{Role: "user", Content: body}
			require.Contains(t, body, "<content>Main &lt;clause&gt; &amp; amount</content>")
			if tc.agent {
				message.Role = "tool"
				message.Name = "search_knowledge"
				message.ToolCallID = "call"
				stepCtx := context.WithValue(ctx, sourceStepKey{}, "step")
				CaptureSelectedDocumentSearch(stepCtx, rows)
				CaptureSelectedDocumentSearch(stepCtx, rows)
				out := ConsumedToolOutput{StepID: "step", ToolCallID: "call", OutputHash: SourceHash([]byte("result"))}
				if tc.name == "wrong-receipt" {
					out.StepID = "another"
				}
				if tc.name == "history" {
					message.TurnID = "past"
				}
				if tc.name == "different-run" {
					h, _ := SourceRunFromContext(ctx)
					h.RunID = "different"
					ctx = context.WithValue(ctx, sourceRunKey{}, h)
				}
				ctx = WithConsumedToolOutputs(ctx, []ConsumedToolOutput{out})
			}
			if tc.name == "truncated" {
				message.Content = strings.Split(body, "</content>")[0]
			}
			if tc.name == "changed-body" {
				message.Content = strings.Replace(message.Content, "Main", "Changed", 1)
			}
			var call *SourceCall
			if tc.name == "wrong-version-correction" {
				call = &SourceCall{correctionItems: []types.CorrectionReference{{DocumentID: "doc-a", VersionID: "another-version"}}}
			}
			anchors := BindSelectedDocumentFeedback(ctx, reg, []chat.Message{message}, rows, tc.agent, call)
			require.Equal(t, tc.checks, checks)
			require.False(t, MultiKBEvidenceEnabled(ctx))
			require.Empty(t, summary.Metadata)
			if !tc.pin {
				require.Empty(t, anchors)
				require.Equal(t, original, row.Metadata)
				return
			}
			require.Equal(t, "v-a", rows[0].Metadata["source_version_id"])
			require.Empty(t, row.Metadata["source_version_id"])
			require.Empty(t, original["source_version_id"])
			require.Len(t, anchors, 1)
			answer := &types.Message{ID: "msg", SessionID: "session", Role: "assistant", IsCompleted: true,
				Content: `<kb doc="Title" chunk_id="3ff22567-fd9a-4de5-afb1-30a874556799" kb_id="kb-a" />`, KnowledgeReferences: rows}
			if tc.name == "uncited" {
				answer.Content = "No citations"
			}
			answer.SealFeedbackCitations(7, anchors)
			if tc.name == "uncited" {
				require.Empty(t, answer.CurrentFeedbackCitations(7))
				return
			}
			// Round-trip both persisted columns: feedback must survive reload.
			raw, err := answer.KnowledgeReferences.Value()
			require.NoError(t, err)
			answer.KnowledgeReferences = nil
			require.NoError(t, answer.KnowledgeReferences.Scan(raw))
			raw, err = answer.ExecutionContext.Value()
			require.NoError(t, err)
			answer.ExecutionContext = types.MessageExecutionContext{}
			require.NoError(t, answer.ExecutionContext.Scan(raw))
			require.Empty(t, answer.KnowledgeReferences[1].Metadata["source_version_id"])
			pins := answer.CurrentFeedbackCitations(7)
			require.Len(t, pins, 1)
			require.Equal(t, "v-a", pins[0].VersionID)
			require.Equal(t, "3ff22567-fd9a-4de5-afb1-30a874556799", pins[0].ChunkID)
		})
	}
}
