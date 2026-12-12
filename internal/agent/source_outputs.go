package agent

import (
	"context"
	"encoding/json"
	"sync"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

type searchOutputReceipt struct {
	turn         *checkedAnswerTurn
	checked      *agenttools.CheckedKnowledge
	output       extensionbridge.ConsumedToolOutput
	runID        string
	result       *types.ToolResult
	renderedHash string
}

// searchOutputReceipts follows successful native search results from tool
// execution into the live model messages. Calls may finish in parallel.
type searchOutputReceipts struct {
	mu     sync.Mutex
	byCall map[string]searchOutputReceipt
}

func (r *searchOutputReceipts) record(ctx context.Context, output extensionbridge.ConsumedToolOutput, result *types.ToolResult) {
	run, tracked := extensionbridge.SourceRunFromContext(ctx)
	if !tracked || output.StepID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byCall == nil {
		r.byCall = make(map[string]searchOutputReceipt)
	}
	if _, duplicate := r.byCall[output.ToolCallID]; duplicate {
		r.byCall[output.ToolCallID] = searchOutputReceipt{}
		return
	}
	r.byCall[output.ToolCallID] = searchOutputReceipt{output: output, runID: run.RunID, result: result}
}

// A slice is a request-local proof for one exact tool result, never a
// substitute for an acknowledged provenance step, download or copy right.
func (r *searchOutputReceipts) recordCurrent(ctx context.Context, turn *checkedAnswerTurn, id string, output extensionbridge.ConsumedToolOutput, checked *agenttools.CheckedKnowledge) {
	if turn == nil || checked == nil || checked.Result == nil || !checked.Result.Success || id == "" {
		return
	}
	body, err := json.Marshal(checked.Result)
	if err != nil {
		return
	}
	hash := extensionbridge.SourceHash(append(body, '\n'))
	receipt := searchOutputReceipt{turn: turn, checked: checked, result: checked.Result}
	if run, tracked := extensionbridge.SourceRunFromContext(ctx); tracked && output.StepID != "" && output.ToolCallID == id && output.OutputHash == hash {
		receipt.runID, receipt.output = run.RunID, output
	} else {
		receipt.output.OutputHash = hash
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byCall == nil {
		r.byCall = make(map[string]searchOutputReceipt)
	}
	if _, dup := r.byCall[id]; dup {
		receipt = searchOutputReceipt{}
	}
	r.byCall[id] = receipt
}

// Only live tool messages actually dispatched to the model can contribute
// references. A replayed, truncated or rewritten opening cannot authorize an answer.
func (r *searchOutputReceipts) current(turn *checkedAnswerTurn, messages []chat.Message) []*agenttools.CheckedKnowledge {
	r.mu.Lock()
	defer r.mu.Unlock()
	var checked []*agenttools.CheckedKnowledge
	seen := map[string]bool{}
	for _, m := range messages {
		if m.Role != "tool" || m.TurnID != "" {
			continue
		}
		v, ok := r.byCall[m.ToolCallID]
		if !ok || v.turn != turn {
			continue
		}
		if m.Name != agenttools.ToolSearchKnowledge || seen[m.ToolCallID] || v.checked == nil || v.renderedHash == "" || v.renderedHash != extensionbridge.SourceFieldHash(m.Content) {
			return nil
		}
		seen[m.ToolCallID] = true
		checked = append(checked, v.checked)
	}
	if !seen[turn.openingID] {
		return nil
	}
	return checked
}

// bind accepts only the actual result object and the unmodified result bytes
// recorded by the tool step. A replayed result has no request-local receipt.
func (r *searchOutputReceipts) bind(call types.ToolCall, message chat.Message) {
	if call.Name != agenttools.ToolSearchKnowledge || call.Result == nil || !call.Result.Success {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	receipt := r.byCall[call.ID]
	if receipt.result != call.Result || message.Content == "" {
		return
	}
	body, err := json.Marshal(call.Result)
	if err != nil || extensionbridge.SourceHash(append(body, '\n')) != receipt.output.OutputHash {
		return
	}
	receipt.renderedHash = extensionbridge.SourceFieldHash(message.Content)
	r.byCall[call.ID] = receipt
}

func (r *searchOutputReceipts) consumed(ctx context.Context, messages []chat.Message) []extensionbridge.ConsumedToolOutput {
	run, tracked := extensionbridge.SourceRunFromContext(ctx)
	if !tracked {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.byCall) == 0 {
		return nil
	}
	counts := make(map[string]int, len(r.byCall))
	for _, message := range messages {
		if message.Role == "tool" && message.TurnID == "" {
			counts[message.ToolCallID]++
		}
	}
	var outputs []extensionbridge.ConsumedToolOutput
	for _, message := range messages {
		if message.Role != "tool" || message.Name != agenttools.ToolSearchKnowledge || message.TurnID != "" || counts[message.ToolCallID] != 1 {
			continue
		}
		receipt := r.byCall[message.ToolCallID]
		if receipt.runID != run.RunID || receipt.result == nil || receipt.renderedHash == "" || receipt.renderedHash != extensionbridge.SourceFieldHash(message.Content) {
			continue
		}
		if count, _ := receipt.result.Data["count"].(int); count <= 0 {
			continue
		}
		outputs = append(outputs, receipt.output)
		if len(outputs) == 128 {
			break
		}
	}
	return outputs
}

// references joins reviewed correction identities to original chunks from the
// same search outputs that were actually presented to the provider.
func (r *searchOutputReceipts) references(outputs []extensionbridge.ConsumedToolOutput, corrections []types.CorrectionReference) []*types.SearchResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	type chunkKey struct{ document, chunk string }
	items := make(map[chunkKey][]types.CorrectionReference)
	for _, item := range corrections {
		key := chunkKey{item.DocumentID, item.ChunkID}
		items[key] = append(items[key], item)
	}
	seen := make(map[chunkKey]bool)
	var refs []*types.SearchResult
	for _, output := range outputs {
		receipt := r.byCall[output.ToolCallID]
		if receipt.output != output || receipt.result == nil {
			continue
		}
		rows, _ := receipt.result.Data["results"].([]map[string]interface{})
		for _, row := range rows {
			id, _ := row["chunk_id"].(string)
			doc, _ := row["knowledge_id"].(string)
			kb, _ := row["knowledge_base_id"].(string)
			key := chunkKey{doc, id}
			if id == "" || doc == "" || kb == "" || seen[key] {
				continue
			}
			seen[key] = true
			body, _ := row["content"].(string)
			title, _ := row["knowledge_title"].(string)
			chunkType, _ := row["chunk_type"].(string)
			index, _ := row["chunk_index"].(int)
			score, _ := row["score"].(float64)
			locators, _ := row["source_locators"].(types.SourceLocators)
			refs = append(refs, &types.SearchResult{
				ID: id, KnowledgeID: doc, KnowledgeBaseID: kb, KnowledgeTitle: title, Content: body,
				ChunkType: chunkType, ChunkIndex: index, Score: score, SourceLocators: locators,
				CorrectionItems: items[key],
			})
		}
	}
	return refs
}
