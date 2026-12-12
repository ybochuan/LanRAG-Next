package chatpipeline

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
)

var ErrEvidenceBudget = &PluginError{Err: errors.New("verification candidate budget exceeded"), ErrorType: "evidence_budget"}

type evidenceIdentity struct{ kb, doc, id string }

func evidenceKey(r *types.SearchResult) evidenceIdentity {
	return evidenceIdentity{r.KnowledgeBaseID, r.KnowledgeID, r.ID}
}

func evidenceSlicePriority(hits, pins []*types.SearchResult) map[evidenceIdentity]int {
	order := map[evidenceIdentity]int{}
	for _, rows := range [][]*types.SearchResult{pins, hits} {
		for _, r := range rows {
			if r == nil || r.ID == "" || r.KnowledgeID == "" || r.KnowledgeBaseID == "" {
				continue
			}
			k := evidenceKey(r)
			if _, ok := order[k]; !ok {
				order[k] = len(order)
			}
		}
	}
	return order
}

// Candidates here are already unique, scope-checked native citation rows, not parent bodies.
// Prefer approved correction pins and direct retrieval hits. Keep their existing output order.
// Never split one library across checks: cross-document applicability is assessed together.
func boundedEvidenceForSlice(rows []*types.SearchResult, priority map[evidenceIdentity]int) []*types.SearchResult {
	docs := map[string]bool{}
	for _, r := range rows {
		docs[r.KnowledgeID] = true
	}
	if len(rows) <= extensionbridge.MaxEvidenceSliceChunks && len(docs) <= extensionbridge.MaxEvidenceSliceDocs {
		return rows
	}
	indices := make([]int, len(rows))
	for i := range rows {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		a, okA := priority[evidenceKey(rows[indices[i]])]
		b, okB := priority[evidenceKey(rows[indices[j]])]
		if okA != okB {
			return okA
		}
		return okA && a < b
	})
	kept := make([]bool, len(rows))
	clear(docs)
	n := 0
	for _, i := range indices {
		if n == extensionbridge.MaxEvidenceSliceChunks {
			break
		}
		doc := rows[i].KnowledgeID
		if !docs[doc] && len(docs) == extensionbridge.MaxEvidenceSliceDocs {
			continue
		}
		docs[doc] = true
		kept[i] = true
		n++
	}
	out := make([]*types.SearchResult, 0, n)
	for i, r := range rows {
		if kept[i] {
			out = append(out, r)
		}
	}
	return out
}

func retrievalIssue(ctx context.Context, cm *types.ChatManage, err *PluginError, candidates int) string {
	if err == nil || ctx.Err() != nil {
		return ""
	}
	m := answerEvidenceFrom(ctx)
	if err == ErrEvidenceBudget {
		return "evidence_budget"
	}
	if err == ErrNoVerifiedAnswer && m != nil && m.status == "project_required" {
		return "project_required"
	}
	if err == ErrSearchNothing || err == ErrNoVerifiedAnswer || err.ErrorType == ErrSearch.ErrorType {
		embed := m != nil && m.embeddingUnavailable
		rank := cm != nil && cm.RerankDiagnostics != nil && (cm.RerankDiagnostics.Outcome == types.RerankOutcomeModelError || cm.RerankDiagnostics.Outcome == types.RerankOutcomeModelUnavailable)
		if embed && rank {
			return "embedding_and_reranker_unavailable"
		}
		if embed {
			return "embedding_unavailable"
		}
		if rank {
			return "reranker_unavailable"
		}
		if err == ErrNoVerifiedAnswer {
			return "evidence_unverified"
		}
		if err == ErrSearchNothing {
			if candidates > 0 {
				return "low_relevance"
			}
			return "no_matches"
		}
		return "retrieval_unavailable"
	}
	return "retrieval_failed"
}

// RetrievalFallbackText returns fixed copy only for recognized outcomes. No raw
// service error, URL, query or source information is ever sent to the UI here.
func RetrievalFallbackText(ctx context.Context, cm *types.ChatManage, err *PluginError, candidates int) string {
	code := retrievalIssue(ctx, cm, err, candidates)
	messages := map[string][3]string{
		"evidence_budget":                    {"命中的原文超过本次可核对的数量，未能生成可靠答案。请缩小范围后重试。", "命中的原文超過本次可核對的數量，未能產生可靠答案。請縮小範圍後重試。", "Too many passages to verify for this answer. Narrow the question and retry."},
		"embedding_and_reranker_unavailable": {"向量检索和重排服务不可用，本次没有足够的可核对资料。请检查 Embedding 和 Reranker 后重试。", "向量檢索和重排服務無法使用，本次沒有足夠的可核對資料。請檢查 Embedding 和 Reranker 後重試。", "Embedding and reranking were unavailable, and too little verifiable material remained. Check both services and retry."},
		"embedding_unavailable":              {"向量检索服务不可用，本次没有足够的可核对资料。请检查 Embedding 服务后重试。", "向量檢索服務無法使用，本次沒有足夠的可核對資料。請檢查 Embedding 服務後重試。", "Embedding was unavailable, and too little verifiable material remained. Check the embedding service and retry."},
		"reranker_unavailable":               {"重排服务不可用，本次没有足够的可核对资料。请检查 Reranker 后重试。", "重排服務無法使用，本次沒有足夠的可核對資料。請檢查 Reranker 後重試。", "Reranking was unavailable, and too little verifiable material remained. Check the reranker and retry."},
		"retrieval_unavailable":              {"本次未能完成知识库检索，请稍后重试。", "本次未能完成知識庫檢索，請稍後重試。", "Knowledge-base search could not complete. Try again later."},
		"low_relevance":                      {fmt.Sprintf("搜到了 %d 条候选，但没有足够相关的资料可用于回答。", candidates), fmt.Sprintf("找到了 %d 條候選，但沒有足夠相關的資料可供回答。", candidates), fmt.Sprintf("Found %d candidates, but none were relevant enough to use.", candidates)},
		"no_matches":                         {"没有找到与问题匹配的资料。", "沒有找到與問題相符的資料。", "No matching material was found."},
	}
	if code == "project_required" || code == "evidence_unverified" {
		return EvidenceFallback(ctx)
	}
	m, ok := messages[code]
	if !ok {
		return ""
	}
	lang := types.LanguageFromContextOrDefault(ctx)
	if lang == "zh-TW" || lang == "zh-HK" {
		return m[1]
	}
	if strings.HasPrefix(lang, "zh") {
		return m[0]
	}
	return m[2]
}

// Preserve a user-configured no-results fallback on genuinely completed search.
// An unavailable service is an operational failure and gets explicit fixed copy.
func DegradedRetrievalFallbackText(ctx context.Context, cm *types.ChatManage, err *PluginError, candidates int) string {
	switch retrievalIssue(ctx, cm, err, candidates) {
	case "embedding_unavailable", "reranker_unavailable", "embedding_and_reranker_unavailable", "retrieval_unavailable":
		return RetrievalFallbackText(ctx, cm, err, candidates)
	}
	return ""
}
