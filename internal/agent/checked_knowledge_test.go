package agent

import (
	"context"
	"encoding/json"
	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

type preparedGlobalSearch struct {
	evidenceSearchStub
	result *agenttools.CheckedKnowledge
}

func (s *preparedGlobalSearch) SearchCheckedKnowledge(_ context.Context, q, question string) (*agenttools.CheckedKnowledge, error) {
	s.queries = append(s.queries, q)
	return s.result, nil
}
func TestGlobalNoCurrentEvidenceNeverReplaysStoredToolResult(t *testing.T) {
	ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
	targets := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}}
	ctx, _ = extensionbridge.BeginSourceRunForTargets(ctx, "owner", "session", "new-attempt", targets)
	ctx = WithKnowledgeEvidence(ctx, false, "Which current policy applies?", "")
	model := &mockChat{}
	e := newTestEngine(t, model)
	e.toolRegistry = agenttools.NewToolRegistry()
	state := &types.AgentState{}
	var visible []string
	for _, kind := range []event.EventType{event.EventAgentToolResult, event.EventAgentReferences, event.EventAgentFinalAnswer} {
		e.eventBus.On(kind, func(_ context.Context, ev event.Event) error {
			b, err := json.Marshal(ev.Data)
			visible = append(visible, string(b))
			return err
		})
	}
	stale := []chat.Message{{Role: "tool", Name: agenttools.ToolSearchKnowledge, ToolCallID: "old-call", TurnID: "older", Content: "PRIOR_TURN_ONLY /old-download"}}
	_, err := e.executeLoop(ctx, state, "Which current policy applies?", stale, nil, "session", "now")
	require.NoError(t, err)
	require.True(t, state.IsComplete)
	require.Zero(t, model.callCount)
	require.Empty(t, state.KnowledgeRefs)
	require.NotContains(t, strings.Join(visible, ""), "PRIOR_TURN_ONLY")
	require.NotContains(t, strings.Join(visible, ""), "/old-download")
}
func TestGlobalKnowledgeAnswerUsesCurrentCheckedToolMessageOnly(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		selected     bool
		bodies       []string
	}{{"default all readable", "checked_no_match", false, []string{"RULE_FROM_A", "ANNEX_FROM_B"}}, {"partial", "partial_sources", true, []string{"RULE_FROM_A"}}, {"all failed", "unavailable", true, nil}, {"no matches", "checked_no_match", true, nil}, {"project required", "project_required", true, nil}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.WithValue(t.Context(), types.TenantIDContextKey, uint64(7))
			ctx, _ = extensionbridge.BeginSourceRunForTargets(ctx, "owner", "session", "attempt", types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "A", TenantID: 7}, {Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "B", TenantID: 7}})
			ctx = WithKnowledgeEvidence(ctx, tc.selected, "Which form is required?", "")
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "answer", Done: true, FinishReason: "stop"}}}}}
			e := newTestEngine(t, model)
			e.toolRegistry = agenttools.NewToolRegistry()
			checked := &agenttools.CheckedKnowledge{Status: tc.status, Result: &types.ToolResult{Success: true, Output: strings.Join(tc.bodies, "\n")}}
			for _, body := range tc.bodies {
				checked.Refs = append(checked.Refs, &types.SearchResult{Content: body})
			}
			search := &preparedGlobalSearch{evidenceSearchStub: evidenceSearchStub{BaseTool: agenttools.NewBaseTool(agenttools.ToolSearchKnowledge, "fixture", json.RawMessage(`{"type":"object"}`))}, result: checked}
			e.toolRegistry.RegisterTool(search)
			var published []byte
			finalStatus := ""
			for _, kind := range []event.EventType{event.EventAgentToolResult, event.EventAgentTool, event.EventAgentReferences, event.EventAgentFinalAnswer} {
				e.eventBus.On(kind, func(_ context.Context, ev event.Event) error {
					b, err := json.Marshal(ev.Data)
					published = append(published, b...)
					if a, ok := ev.Data.(event.AgentFinalAnswerData); ok && a.Done {
						finalStatus = a.CorrectionCheck
					}
					return err
				})
			}
			state := &types.AgentState{}
			req := ctx.Value(knowledgeEvidenceKey{}).(knowledgeEvidenceRequest)
			require.True(t, shouldCheckGlobalKnowledge(ctx, req, e.toolRegistry))
			err := e.globalKnowledgeAnswer(ctx, state, req, "session", "msg", search)
			require.NoError(t, err)
			require.True(t, state.IsComplete)
			require.Equal(t, []string{"Which form is required?"}, search.queries)
			require.Equal(t, len(tc.bodies), len(state.KnowledgeRefs))
			if len(tc.bodies) == 0 {
				require.Zero(t, model.callCount)
			} else {
				require.Equal(t, 1, model.callCount)
				require.NotEmpty(t, model.opts[0].Tools, "authorized global knowledge must retain native ReAct tool access")
			}
			calls, _ := json.Marshal(model.calls)
			both := string(calls) + string(published)
			require.NotContains(t, both, "PRIOR_TURN_ONLY")
			require.NotContains(t, both, "/old-download")
			for _, body := range tc.bodies {
				require.Contains(t, string(calls), body)
				require.Contains(t, string(published), body)
			}
			if len(tc.bodies) < 2 {
				require.NotContains(t, both, "ANNEX_FROM_B")
			}
			if tc.status == "unavailable" {
				require.Equal(t, "no_confirmed_sources", finalStatus)
			} else if len(tc.bodies) == 0 && tc.status == "checked_no_match" {
				require.Empty(t, finalStatus)
			} else {
				require.Equal(t, tc.status, finalStatus)
			}
		})
	}
}

func TestCurrentEvidenceKeepsNativeToolsBetweenRounds(t *testing.T) {
	ctx := WithKnowledgeEvidence(t.Context(), true, "Which form is required?", "")
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{Done: true, FinishReason: "tool_calls", ToolCalls: []types.LLMToolCall{{ID: "call_next", Type: "function", Function: types.FunctionCall{Name: "fixture_inspect", Arguments: "{}"}}}}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "Use form A.", Done: true, FinishReason: "stop"}}},
	}}
	e := newTestEngine(t, model)
	e.toolRegistry = agenttools.NewToolRegistry()
	other := &evidenceSearchStub{BaseTool: agenttools.NewBaseTool("fixture_inspect", "fixture", json.RawMessage(`{"type":"object"}`))}
	e.toolRegistry.RegisterTool(other)
	search := &preparedGlobalSearch{result: &agenttools.CheckedKnowledge{Status: "checked_no_match", Refs: []*types.SearchResult{{Content: "CURRENT", Metadata: map[string]string{"source_evidence_kind": "native_current"}}}, Result: &types.ToolResult{Success: true, Output: "CURRENT"}}}
	s := &types.AgentState{}
	req := ctx.Value(knowledgeEvidenceKey{}).(knowledgeEvidenceRequest)
	require.NoError(t, e.globalKnowledgeAnswer(ctx, s, req, "session", "msg", search))
	require.Len(t, other.queries, 1)
	require.Equal(t, 2, model.callCount)
	require.Len(t, s.KnowledgeRefs, 1)
	require.Equal(t, "Use form A.", s.FinalAnswer)
	require.Empty(t, s.FeedbackCitationSources)
}

func TestCurrentReceiptsRejectStaleOrMutatedProviderMessages(t *testing.T) {
	e := newTestEngine(t, &mockChat{})
	turn := &checkedAnswerTurn{openingID: "live"}
	c := &agenttools.CheckedKnowledge{Refs: []*types.SearchResult{{Content: "BODY"}}, Result: &types.ToolResult{Success: true, Output: "BODY"}}
	e.searchOutputs.recordCurrent(t.Context(), turn, "live", extensionbridge.ConsumedToolOutput{}, c)
	step := types.AgentStep{ToolCalls: []types.ToolCall{{ID: "live", Name: agenttools.ToolSearchKnowledge, Result: c.Result}}}
	encoded := e.modelContext.EncodeMessages(e.appendToolResults(emptyMessages(), step))
	require.Len(t, e.searchOutputs.current(turn, encoded), 1)
	require.Empty(t, e.searchOutputs.current(&checkedAnswerTurn{openingID: "live"}, encoded))
	require.Empty(t, e.searchOutputs.current(turn, append(encoded, encoded[len(encoded)-1])))
	encoded[len(encoded)-1].TurnID = "old"
	require.Empty(t, e.searchOutputs.current(turn, encoded))
	encoded[len(encoded)-1].TurnID = ""
	encoded[len(encoded)-1].Content += "tampered"
	require.Empty(t, e.searchOutputs.current(turn, encoded))
}
