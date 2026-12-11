package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	chatpipeline "github.com/Tencent/WeKnora/internal/application/service/chat_pipeline"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// Exercise the native session stage loop, real Web event types and model boundary.
// Only the evidence transport and LLM are synthetic, never a user's Host or models.
func TestMultiKBAnswerSessionReferencesAndProvider(t *testing.T) {
	for _, mode := range []string{"both", "partial", "none", "no_hits", "project"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("v", 32))
			t.Setenv("AGENTRAG_MANAGEMENT_KEY", "")
			// This fixture exercises the session-to-checker boundary, not the separately
			// tested production bridge protocol. Never bind or contact the desktop Host.
			type slice struct {
				KB              string
				Inputs          []extensionbridge.SourceInput
				Query, Question string
			}
			calls := make(chan string, 4)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q slice
				if r.Method != http.MethodPost || r.URL.Path != "/slice" || json.NewDecoder(r.Body).Decode(&q) != nil || q.Query == "" || q.Question == "" || len(q.Inputs) == 0 {
					http.Error(w, "unexpected check", 400)
					return
				}
				calls <- q.KB
				if mode == "none" || mode == "partial" && q.KB == "kb-b" {
					http.Error(w, "unavailable", 503)
					return
				}
				doc := "doc-" + strings.TrimPrefix(q.KB, "kb-")
				status := "checked_no_match"
				if mode == "project" {
					status = "project_required"
				}
				_ = json.NewEncoder(w).Encode(extensionbridge.EvidenceSliceResult{Versions: map[string]string{doc: "v-" + doc}, Status: status})
			}))
			t.Cleanup(srv.Close)
			check := func(ctx context.Context, kb string, fields []extensionbridge.SourceInput, query, question string) (out extensionbridge.EvidenceSliceResult, err error) {
				body, err := json.Marshal(slice{kb, fields, query, question})
				if err != nil {
					return out, err
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/slice", bytes.NewReader(body))
				if err != nil {
					return out, err
				}
				resp, err := srv.Client().Do(req)
				if err != nil {
					return out, err
				}
				defer resp.Body.Close()
				if resp.StatusCode != 200 {
					return out, fmt.Errorf("fixture: %s", resp.Status)
				}
				err = json.NewDecoder(resp.Body).Decode(&out)
				return out, err
			}
			cm := &types.ChatManage{}
			cm.Query = "What changed?"
			cm.SessionID = "session"
			cm.UserMessageID = "do-not-store-a-rendered-copy"
			cm.TenantID = 7
			cm.FallbackResponse = "Nothing found"
			cm.SummaryConfig.ContextTemplate = "{{contexts}}\n{{query}}"
			cm.SearchTargets = types.SearchTargets{
				&types.SearchTarget{TenantID: 7, KnowledgeBaseID: "kb-a", Type: types.SearchTargetTypeKnowledgeBase},
				&types.SearchTarget{TenantID: 7, KnowledgeBaseID: "kb-b", Type: types.SearchTargetTypeKnowledgeBase},
				&types.SearchTarget{TenantID: 7, KnowledgeBaseID: "not-hit", Type: types.SearchTargetTypeKnowledgeBase},
			}
			if mode != "no_hits" {
				cm.MergeResult = []*types.SearchResult{
					{ID: "chunk-a", KnowledgeID: "doc-a", KnowledgeBaseID: "kb-a", KnowledgeTitle: "Same title", Content: "FIRST-POLICY"},
					{ID: "chunk-b", KnowledgeID: "doc-b", KnowledgeBaseID: "kb-b", KnowledgeTitle: "Same title", Content: "SECOND-POLICY", Metadata: map[string]string{"related_attachments": "STALE-LINK"}},
				}
			}
			b := event.NewEventBus()
			cm.EventBus = b.AsEventBusInterface()
			ended := make(chan event.AgentFinalAnswerData, 1)
			var refs []string
			var refEvents int
			b.On(event.EventAgentReferences, func(_ context.Context, ev event.Event) error {
				refEvents++
				for _, row := range ev.Data.(event.AgentReferencesData).References.([]*types.SearchResult) {
					refs = append(refs, row.ID)
					require.Empty(t, row.Metadata["related_attachments"])
				}
				return nil
			})
			b.On(event.EventAgentFinalAnswer, func(_ context.Context, ev event.Event) error {
				d := ev.Data.(event.AgentFinalAnswerData)
				if d.Done {
					ended <- d
				}
				return nil
			})
			ctx, _ := extensionbridge.BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", cm.SearchTargets)
			ctx = chatpipeline.WithAnswerEvidence(ctx)
			model := new(captureChatModel)
			manager := chatpipeline.NewEventManager()
			chatpipeline.NewPluginIntoChatMessageWithChecker(manager, nil, nil, check)
			chatpipeline.NewPluginChatCompletionStream(manager, &stubModelService{chatModel: model})
			s := &sessionService{eventManager: manager}
			require.NoError(t, s.KnowledgeQAByEvent(ctx, cm, []types.EventType{types.INTO_CHAT_MESSAGE, types.CHAT_COMPLETION_STREAM}))
			var end event.AgentFinalAnswerData
			select {
			case end = <-ended:
			case <-time.After(3 * time.Second):
				t.Fatal("no terminal answer")
			}
			var visited []string
			for len(calls) != 0 {
				visited = append(visited, <-calls)
			}
			if mode == "no_hits" {
				require.Empty(t, visited)
				require.Empty(t, model.lastMessages)
				require.Equal(t, "Nothing found", end.Content)
				return
			}
			require.Equal(t, []string{"kb-a", "kb-b"}, visited)
			if mode == "none" || mode == "project" {
				require.Zero(t, refEvents)
				require.Empty(t, model.lastMessages)
				require.Empty(t, end.CorrectionCheck)
				expected := chatpipeline.NoVerifiedAnswer
				if mode == "project" {
					expected = chatpipeline.NeedProjectAnswer
				}
				require.Equal(t, expected, end.Content)
				return
			}
			var actual string
			for _, msg := range model.lastMessages {
				actual += msg.Content
			}
			require.Equal(t, 1, refEvents)
			require.Contains(t, actual, "FIRST-POLICY")
			require.NotContains(t, actual, "STALE-LINK")
			if mode == "partial" {
				require.Equal(t, []string{"chunk-a"}, refs)
				require.NotContains(t, actual, "SECOND-POLICY")
				require.NotContains(t, cm.UserContent, "SECOND-POLICY")
				require.Equal(t, "partial_sources", end.CorrectionCheck)
			} else {
				require.Equal(t, []string{"chunk-a", "chunk-b"}, refs)
				require.Contains(t, actual, "SECOND-POLICY")
				require.Equal(t, "checked_no_match", end.CorrectionCheck)
			}
		})
	}
}
