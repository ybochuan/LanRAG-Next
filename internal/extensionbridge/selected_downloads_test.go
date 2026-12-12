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

// Exercise the shared ordinary/Agent handoff, not a standalone intent classifier.
func TestSelectedParentDownload(t *testing.T) {
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", strings.Repeat("k", 32))
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("x", 32))
	oldSource, oldBridge := sourceHTTPClient, bridgeHTTPClient
	t.Cleanup(func() { sourceHTTPClient, bridgeHTTPClient = oldSource, oldBridge })
	const ask = "请给我这份制度的附件下载链接。"
	const chunk = "3ff22567-fd9a-4de5-afb1-30a874556799"
	const text = "Verified clause."
	for _, tc := range []struct {
		name, question string
		fetch, card    bool
	}{
		{"manual", ask, true, true},
		{"confirmed", "请列出这份制度有哪些附件并给出下载入口。", true, true},
		{"english", "Please download the attachments.", true, true},
		{"links", "附件链接在哪里？", true, true},
		{"short", "附件下载", true, true},
		{"topic", "附件下载链接的有效期是多久？", false, false},
		{"not-a-command", "Who may download attachments according to the policy?", false, false},
		{"negation-en", "Don't download the attachments.", false, false},
		{"mixed", ask, true, true},
		{"plain", "条款规定多久？", false, false},
		{"rewrite-only", "正文讲了什么？", false, false},
		{"fields", "附件 A 的表格有哪些字段？", false, false},
		{"checklist", "哪些附件必须填？", false, false},
		{"no-attachment", "下载这份制度", false, false},
		{"not-request", "附件下载流程有什么条件？", false, false},
		{"negated", "请不要给我附件下载链接", false, false},
		{"specific", "请下载附件 A", false, false},
		{"history", "给我旧版的附件下载链接", false, false},
		{"viewer", ask, false, false},
		{"other-tenant", ask, false, false},
		{"key-scope", ask, false, false},
		{"no-retrieve", ask, false, false},
		{"tag", ask, false, false},
		{"scope-tag", ask, false, false},
		{"no-ledger", ask, false, false},
		{"unverified", ask, false, false},
		{"old-pin", ask, false, false},
		{"unconsumed", ask, false, false},
		{"stale", ask, true, false},
		{"revoked", ask, true, false},
		{"wrong-owner", ask, true, false},
		{"wrong-child", ask, true, false},
		{"wrong-kb", ask, true, false},
		{"wrong-tenant", ask, true, false},
		{"wrong-request", ask, true, false},
		{"wrong-key", ask, true, false},
		{"partial", ask, true, false},
		{"candidate", ask, true, false},
		{"template", ask, true, false},
		{"truncated", ask, true, false},
		{"unbound", ask, true, false},
		{"duplicate", ask, true, false},
	} {
		for _, agent := range []bool{false, true} {
			t.Run(map[bool]string{false: "ordinary/", true: "agent/"}[agent]+tc.name, func(t *testing.T) {
				sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(req *http.Request) (*http.Response, error) {
					var q sourceRequest
					require.NoError(t, json.NewDecoder(req.Body).Decode(&q))
					var data any
					switch req.URL.Path {
					case "/provenance/runs/begin":
						if tc.name == "no-ledger" {
							return nil, ErrUnattributed
						}
						data = SourceRunHandle{Scope: q.Scope, RunID: "run", Capability: strings.Repeat("b", 64)}
					case evidenceSlicePath:
						if tc.name == "unverified" {
							return nil, ErrUnattributed
						}
						require.Equal(t, []relatedGrant{{KB: "kb-a", Docs: []string{"parent"}}}, q.Slice.Grants)
						data = EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"parent": "version"}}
					default:
						t.Fatalf("unexpected endpoint %s", req.URL.Path)
					}
					b, _ := json.Marshal(map[string]any{"success": true, "scope": q.Scope, "request_id": q.RequestID, "data": data})
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
				})}
				lookups, legacy := 0, 0
				bridgeHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(req *http.Request) (*http.Response, error) {
					if req.URL.Path == "/bridge/after-retrieve" {
						legacy++
						return nil, ErrUnattributed
					}
					require.Equal(t, "/bridge/bound-attachment-cards", req.URL.Path)
					lookups++
					var q boundPinsRequest
					require.NoError(t, json.NewDecoder(req.Body).Decode(&q))
					require.Equal(t, boundPinsRequest{q.RequestID, 7, "kb-a", map[string]string{"parent": "version"}}, q)
					a := RelatedAttachment{KnowledgeID: "child", ParentDocumentID: "parent", KnowledgeBaseID: "kb-a", FileName: "form.pdf", DownloadURL: "/api/v1/knowledge/child/download", MappingStatus: "manual"}
					r := boundPinsResponse{q.RequestID, q.Tenant, []string{"kb-a"}, nil, false}
					switch tc.name {
					case "wrong-owner":
						a.ParentDocumentID = "other"
					case "wrong-child":
						a.DownloadURL = "/api/v1/knowledge/other/download"
					case "wrong-kb":
						a.KnowledgeBaseID = "other"
					case "wrong-tenant":
						r.Tenant++
					case "wrong-request":
						r.RequestID = "other"
					case "partial":
						r.Partial = true
					case "candidate", "template", "confirmed":
						a.MappingStatus = tc.name
					case "stale", "revoked":
						return nil, ErrUnattributed
					}
					r.Links = map[string][]RelatedAttachment{"parent": {a}}
					switch tc.name {
					case "wrong-key":
						r.Links["other"] = []RelatedAttachment{a}
					case "duplicate":
						r.Links["parent"] = []RelatedAttachment{a, a}
					case "unbound":
						r.Links = nil
					case "mixed":
						a.KnowledgeID = "hidden"
						a.FileName = "candidate.pdf"
						a.DownloadURL = "/api/v1/knowledge/hidden/download"
						a.MappingStatus = "candidate"
						r.Links["parent"] = append(r.Links["parent"], a)
					case "truncated":
						for len(r.Links["parent"]) < 32 {
							r.Links["parent"] = append(r.Links["parent"], a)
						}
					}
					b, _ := json.Marshal(r)
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
				})}
				ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
				caller := types.Caller{UserID: "user", TenantID: 7, Role: types.TenantRoleContributor}
				target := &types.SearchTarget{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "kb-a", KnowledgeIDs: []string{"parent"}}
				switch tc.name {
				case "viewer":
					caller.Role = types.TenantRoleViewer
				case "other-tenant":
					caller.TenantID = 8
				case "key-scope":
					ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{KnowledgeBaseIDs: types.StringArray{"other"}, Capabilities: types.StringArray{string(types.APIKeyCapabilityRetrieve)}})
				case "no-retrieve":
					ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{})
				case "tag":
					target.TagIDs = []string{"tag"}
				case "scope-tag":
					target.ScopeTagIDs = []string{"tag"}
				}
				ctx = types.WithCaller(ctx, caller)
				ctx, err := BeginSourceRunForTargets(ctx, "user", "session", "attempt", types.SearchTargets{target})
				if tc.name == "no-ledger" {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
				}
				ctx = WithCorrectionQuery(ctx, ask, tc.question)
				ctx = WithChecklistCards(ctx, ParentChecklist(tc.question))
				row := &types.SearchResult{ID: chunk, KnowledgeID: "parent", KnowledgeBaseID: "kb-a", KnowledgeTitle: "Title", Content: text, ChunkType: "text", ContentRevision: 1, Metadata: map[string]string{"related_attachments": "stale"}}
				if tc.name == "old-pin" {
					row.Metadata["source_version_id"] = "wrong"
				}
				rows := []*types.SearchResult{row}
				EnrichAttachmentResults(ctx, 7, []string{"kb-a"}, rows)
				require.Empty(t, row.Metadata["related_attachments"])
				reg := modelcontext.NewRegistry(true)
				body := reg.ModelToolResultForTool("search_knowledge", &types.ToolResult{Success: true, Data: map[string]any{"display_type": "search_results", "results": []map[string]any{{"chunk_id": chunk, "knowledge_id": "parent", "knowledge_base_id": "kb-a", "knowledge_title": "Title", "chunk_index": 1, "content": text, "chunk_type": "text"}}}})
				m := chat.Message{Role: "user", Content: body}
				if tc.name == "unconsumed" {
					m.Content = "omitted"
				}
				if agent {
					m.Role = "tool"
					m.Name = "search_knowledge"
					m.ToolCallID = "call"
					CaptureSelectedDocumentSearch(context.WithValue(ctx, sourceStepKey{}, "step"), rows)
					ctx = WithConsumedToolOutputs(ctx, []ConsumedToolOutput{{StepID: "step", ToolCallID: "call", OutputHash: SourceHash([]byte("result"))}})
				}
				messages := []chat.Message{m}
				sources := BindSelectedDocumentFeedback(ctx, reg, messages, rows, agent, nil)
				require.Equal(t, []chat.Message{m}, messages)
				if tc.fetch {
					require.Len(t, sources, 1, "unmatched parent proof")
				}
				require.Len(t, rows, 1)
				require.Equal(t, text, rows[0].Content)
				require.Equal(t, "parent", rows[0].KnowledgeID)
				require.Empty(t, row.Metadata["related_attachments"])
				require.False(t, MultiKBEvidenceEnabled(ctx))
				require.Equal(t, map[bool]int{false: 0, true: 1}[tc.fetch], lookups)
				require.Zero(t, legacy, "single-file lookup must not fall back to unpinned links")
				cards := rows[0].Metadata["related_attachments"]
				if !tc.card {
					require.Empty(t, cards)
					require.Empty(t, rows[0].Metadata["selected_attachment_download"])
					return
				}
				require.Equal(t, "version", rows[0].Metadata["selected_attachment_download"])
				require.Len(t, sources, 1)
				require.Equal(t, "parent", sources[0].DocumentID)
				require.Equal(t, "version", sources[0].VersionID)
				var got []RelatedAttachment
				require.NoError(t, json.Unmarshal([]byte(cards), &got))
				require.Len(t, got, 1)
				require.Equal(t, "child", got[0].KnowledgeID)
				require.NotContains(t, cards, "candidate")
				require.NotContains(t, messages[0].Content, "form.pdf")
			})
		}
	}
}
