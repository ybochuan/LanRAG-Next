package chatpipeline

import (
	"context"
	"errors"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// PluginSearchParallel implements parallel search functionality combining chunk search and entity search
type PluginSearchParallel struct {
	// Chunk search dependencies
	knowledgeBaseService interfaces.KnowledgeBaseService
	knowledgeService     interfaces.KnowledgeService
	config               *config.Config
	webSearchService     interfaces.WebSearchService
	tenantService        interfaces.TenantService
	sessionService       interfaces.SessionService

	// Entity search dependencies
	graphRepo     interfaces.RetrieveGraphRepository
	chunkRepo     interfaces.ChunkRepository
	knowledgeRepo interfaces.KnowledgeRepository

	// Internal plugins
	searchPlugin       *PluginSearch
	searchEntityPlugin *PluginSearchEntity
}

// NewPluginSearchParallel creates a new parallel search plugin
func NewPluginSearchParallel(
	eventManager *EventManager,
	knowledgeBaseService interfaces.KnowledgeBaseService,
	knowledgeService interfaces.KnowledgeService,
	chunkService interfaces.ChunkService,
	config *config.Config,
	webSearchService interfaces.WebSearchService,
	tenantService interfaces.TenantService,
	sessionService interfaces.SessionService,
	webSearchStateService interfaces.WebSearchStateService,
	webSearchProviderRepo interfaces.WebSearchProviderRepository,
	graphRepository interfaces.RetrieveGraphRepository,
	chunkRepository interfaces.ChunkRepository,
	knowledgeRepository interfaces.KnowledgeRepository,
) *PluginSearchParallel {
	// Create internal plugins without registering them
	searchPlugin := &PluginSearch{
		knowledgeBaseService:  knowledgeBaseService,
		knowledgeService:      knowledgeService,
		chunkService:          chunkService,
		config:                config,
		webSearchService:      webSearchService,
		tenantService:         tenantService,
		sessionService:        sessionService,
		webSearchStateService: webSearchStateService,
		webSearchProviderRepo: webSearchProviderRepo,
	}

	searchEntityPlugin := &PluginSearchEntity{
		graphRepo:     graphRepository,
		chunkRepo:     chunkRepository,
		knowledgeRepo: knowledgeRepository,
	}

	res := &PluginSearchParallel{
		knowledgeBaseService: knowledgeBaseService,
		knowledgeService:     knowledgeService,
		config:               config,
		webSearchService:     webSearchService,
		tenantService:        tenantService,
		sessionService:       sessionService,
		graphRepo:            graphRepository,
		chunkRepo:            chunkRepository,
		knowledgeRepo:        knowledgeRepository,
		searchPlugin:         searchPlugin,
		searchEntityPlugin:   searchEntityPlugin,
	}
	eventManager.Register(res)
	return res
}

// ActivationEvents returns the event types this plugin handles
func (p *PluginSearchParallel) ActivationEvents() []types.EventType {
	return []types.EventType{types.CHUNK_SEARCH_PARALLEL}
}

// OnEvent handles parallel search events - runs chunk search and entity search concurrently
func (p *PluginSearchParallel) OnEvent(ctx context.Context,
	eventType types.EventType, chatManage *types.ChatManage, next func() *PluginError,
) *PluginError {
	// Intent-based skip: query-understand step determined KB retrieval is unnecessary
	if !chatManage.NeedsRetrieval() {
		pipelineInfo(ctx, "SearchParallel", "skip", map[string]interface{}{
			"session_id": chatManage.SessionID,
			"reason":     "intent_no_search",
		})
		return next()
	}

	requestID, _ := types.RequestIDFromContext(ctx)
	// The Bridge contract requires knowledge_ids to be an already enumerated
	// native-authorized document set; a whole-KB target carries none, and an
	// empty list is answered with deny_all. Expand a plain KB target into its
	// documents here so the policy can subtract non-active ones instead of
	// refusing the whole request.
	knowledgeBaseIDs, candidates, scopeErr := p.bridgeRetrievalScope(ctx, chatManage)
	if scopeErr != nil {
		return &PluginError{Err: scopeErr, Description: "Unable to enumerate Bridge retrieval scope", ErrorType: "bridge_before_retrieve_failed"}
	}
	decision, err := extensionbridge.BeforeRetrieve(ctx, map[string]any{
		"request_id":         requestID,
		"session_id":         chatManage.SessionID,
		"mode":               "rag",
		"tenant_id":          chatManage.TenantID,
		"knowledge_base_ids": knowledgeBaseIDs,
		"knowledge_ids":      candidates,
		"original_query":     chatManage.Query,
		"rewritten_query":    chatManage.RewriteQuery,
	})
	if err != nil {
		logger.Error(ctx, "[Bridge] before_retrieve failed, blocking search to prevent policy bypass")
		return &PluginError{
			Err:         err,
			Description: "Extension Bridge before_retrieve failed",
			ErrorType:   "bridge_before_retrieve_failed",
		}
	}
	pipelineInfo(ctx, "SearchParallel", "policy_decision", map[string]interface{}{"candidates": len(candidates), "allowed": len(decision.KnowledgeIDs), "excluded": len(decision.ExcludedDocumentIDs), "deny_all": decision.DenyAll})
	if decision.DenyAll {
		chatManage.SearchResult = nil
		return ErrSearchNothing
	}

	pipelineInfo(ctx, "SearchParallel", "start", map[string]interface{}{
		"session_id":    chatManage.SessionID,
		"has_entities":  len(chatManage.Entity) > 0,
		"rewrite_query": chatManage.RewriteQuery,
	})

	// Deep-copy to avoid concurrent read/write on shared slice fields
	chunkCM := chatManage.Clone()
	chunkCM.SearchResult = nil
	entityCM := chatManage.Clone()
	entityCM.SearchResult = nil

	noop := func() *PluginError { return nil }

	tasks := []ParallelTask{
		{
			Name: "chunk_search",
			Run: func() *PluginError {
				err := p.searchPlugin.OnEvent(ctx, types.CHUNK_SEARCH, chunkCM, noop)
				pipelineInfo(ctx, "SearchParallel", "chunk_search_done", map[string]interface{}{
					"result_count": len(chunkCM.SearchResult),
					"has_error":    err != nil && err != ErrSearchNothing,
				})
				if err == ErrSearchNothing {
					return nil
				}
				return err
			},
		},
		{
			Name: "entity_search",
			Run: func() *PluginError {
				if len(chatManage.Entity) == 0 {
					pipelineInfo(ctx, "SearchParallel", "entity_search_skip", map[string]interface{}{
						"reason": "no_entities",
					})
					return nil
				}
				err := p.searchEntityPlugin.OnEvent(ctx, types.ENTITY_SEARCH, entityCM, noop)
				pipelineInfo(ctx, "SearchParallel", "entity_search_done", map[string]interface{}{
					"result_count": len(entityCM.SearchResult),
					"has_error":    err != nil && err != ErrSearchNothing,
				})
				if err == ErrSearchNothing {
					return nil
				}
				return err
			},
		},
	}

	errs := RunParallel(tasks...)

	// Merge results from both searches
	chatManage.SearchResult = append(chunkCM.SearchResult, entityCM.SearchResult...)
	chatManage.CorrectionCandidates = p.correctionSearchResults(ctx, chatManage, decision.KnowledgeIDs)
	chatManage.SearchResult = removeDuplicateResults(chatManage.SearchResult)
	chatManage.SearchResult = filterBridgeResults(chatManage.SearchResult, decision.KnowledgeIDs, decision.ExcludedDocumentIDs)

	// Recovery sees only successful native retrievals. Do not reinterpret a
	// permission exclusion or an upstream failure as missing source material.
	if m := answerEvidenceFrom(ctx); m != nil && len(errs) == 0 && len(decision.KnowledgeIDs) > 0 && (len(chunkCM.SearchResult)+len(entityCM.SearchResult) == 0 || len(chatManage.SearchResult) > 0) {
		m.lateReverse = func(hits []string) extensionbridge.CorrectionEvidence {
			return p.recoverApprovedSources(ctx, chatManage, hits, decision.KnowledgeIDs, decision.ExcludedDocumentIDs)
		}
		if kbs, miss := extensionbridge.CorrectionProbeLibraries(chatManage.SearchResult, chatManage.SearchTargets); miss {
			m.lateReverse = nil
			m.reverse = p.recoverApprovedSources(ctx, chatManage, kbs, decision.KnowledgeIDs, decision.ExcludedDocumentIDs)
			if m.reverse.ProjectRequired && len(m.reverse.Rows) == 0 && len(chatManage.SearchResult) == 0 {
				m.status = "project_required"
				return ErrNoVerifiedAnswer
			}
			if len(chatManage.SearchResult) == 0 && len(m.reverse.Rows) == 0 {
				switch m.reverse.Status {
				case "project_required":
					m.status = "project_required"
					return ErrNoVerifiedAnswer
				case "unavailable", "partial":
					return ErrNoVerifiedAnswer
				}
			}
		}
	}
	for name, err := range errs {
		logger.Warnf(ctx, "[SearchParallel] %s error: %v", name, err.Err)
	}

	pipelineInfo(ctx, "SearchParallel", "complete", map[string]interface{}{
		"session_id":     chatManage.SessionID,
		"chunk_results":  len(chunkCM.SearchResult),
		"entity_results": len(entityCM.SearchResult),
		"total_results":  len(chatManage.SearchResult),
		"error_count":    len(errs),
	})

	if m := answerEvidenceFrom(ctx); m != nil && len(m.reverse.Rows) > 0 {
		return next()
	}
	if len(chatManage.SearchResult) == 0 && len(chatManage.CorrectionCandidates) == 0 {
		if err, ok := errs["chunk_search"]; ok {
			return err
		}
		return ErrSearchNothing
	}

	return next()
}

func (p *PluginSearchParallel) bridgeRetrievalScope(ctx context.Context, chatManage *types.ChatManage) ([]string, []string, error) {
	candidates := chatManage.KnowledgeIDs
	knowledgeBaseIDs := chatManage.KnowledgeBaseIDs
	resolvedTags := hasResolvedTagTargets(chatManage.SearchTargets)
	// A file mention is not a whole-KB mention. Native scope resolution already
	// attached the owning KB/tenant to each authorized document. Borrow only
	// that identity for M2 and retain exactly the selected, resolved IDs.
	if !resolvedTags && len(knowledgeBaseIDs) == 0 && len(candidates) > 0 {
		if len(candidates) > extensionbridge.MaxRetrieveDocuments {
			return nil, nil, extensionbridge.ErrRetrieveScopeTooLarge
		}
		owner := map[string]string{}
		for _, t := range chatManage.SearchTargets {
			if t == nil || t.Type != types.SearchTargetTypeKnowledge || t.TenantID == 0 || t.TenantID != chatManage.TenantID || t.KnowledgeBaseID == "" || len(t.TagIDs) > 0 || len(t.ScopeTagIDs) > 0 {
				continue
			}
			for _, d := range t.KnowledgeIDs {
				if prev, ok := owner[d]; ok && prev != t.KnowledgeBaseID {
					return nil, nil, errors.New("ambiguous authorized document scope")
				}
				owner[d] = t.KnowledgeBaseID
			}
		}
		var kbs, docs []string
		seenKB := map[string]bool{}
		for _, d := range candidates {
			k := owner[d]
			if k == "" || d == "" {
				continue
			}
			delete(owner, d)
			docs = append(docs, d)
			if !seenKB[k] {
				kbs = append(kbs, k)
				seenKB[k] = true
			}
		}
		if len(docs) == 0 {
			return nil, nil, errors.New("no authorized document IDs for the requested file scope")
		}
		return kbs, docs, nil
	}
	var scopeErr error
	if len(candidates) == 0 || resolvedTags {
		candidates, scopeErr = p.enumerateAuthorizedDocuments(ctx, chatManage)
	}
	if resolvedTags {
		knowledgeBaseIDs = chatManage.SearchTargets.GetAllKnowledgeBaseIDs()
	}
	if len(candidates) > extensionbridge.MaxRetrieveDocuments {
		scopeErr = extensionbridge.ErrRetrieveScopeTooLarge
	}
	return knowledgeBaseIDs, candidates, scopeErr
}

func hasResolvedTagTargets(targets types.SearchTargets) bool {
	for _, target := range targets {
		if target != nil && target.Type == types.SearchTargetTypeKnowledge &&
			len(target.KnowledgeIDs) > 0 && len(target.ScopeTagIDs) > 0 && len(target.TagIDs) == 0 {
			return true
		}
	}
	return false
}

// enumerateAuthorizedDocuments converts the authorized native targets to
// explicit candidates. Unresolved tag targets cannot be expanded to whole KBs.
func (p *PluginSearchParallel) enumerateAuthorizedDocuments(ctx context.Context, cm *types.ChatManage) ([]string, error) {
	if len(cm.SearchTargets) == 0 {
		return nil, errors.New("no authorized retrieval scope")
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, target := range cm.SearchTargets {
		if target != nil && target.Type == types.SearchTargetTypeKnowledge && len(target.KnowledgeIDs) > 0 && len(target.TagIDs) == 0 && target.TenantID == cm.TenantID {
			for _, id := range target.KnowledgeIDs {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
			continue
		}
		if p.knowledgeService == nil || target == nil || target.Type != types.SearchTargetTypeKnowledgeBase || len(target.KnowledgeIDs) > 0 || len(target.TagIDs) > 0 || len(target.ScopeTagIDs) > 0 {
			return nil, errors.New("no authorized document IDs for the requested retrieval scope")
		}
		docs, err := p.knowledgeService.ListKnowledgeByKnowledgeBaseID(ctx, target.KnowledgeBaseID)
		if err != nil {
			return nil, errors.New("failed to enumerate authorized documents for retrieval")
		}
		for _, doc := range docs {
			if doc == nil || doc.ID == "" || doc.EnableStatus != "enabled" || doc.ParseStatus != types.ParseStatusCompleted || seen[doc.ID] {
				continue
			}
			seen[doc.ID] = true
			ids = append(ids, doc.ID)
			if len(ids) > extensionbridge.MaxRetrieveDocuments {
				return nil, extensionbridge.ErrRetrieveScopeTooLarge
			}
		}
	}
	pipelineInfo(ctx, "SearchParallel", "enumerated_documents", map[string]interface{}{"count": len(ids), "targets": len(cm.SearchTargets)})
	return ids, nil
}

// Apply the same exclusion to chunk and entity results before any later stage.
func filterBridgeResults(results []*types.SearchResult, allowedIDs, excludedIDs []string) []*types.SearchResult {
	allowed := make(map[string]bool, len(allowedIDs))
	for _, id := range allowedIDs {
		allowed[id] = true
	}
	excluded := make(map[string]bool, len(excludedIDs))
	for _, id := range excludedIDs {
		excluded[id] = true
	}
	filtered := results[:0]
	for _, result := range results {
		if result != nil && !excluded[result.KnowledgeID] && (allowed[result.KnowledgeID] || result.MatchType == types.MatchTypeWebSearch) {
			filtered = append(filtered, result)
		}
	}
	return filtered
}
