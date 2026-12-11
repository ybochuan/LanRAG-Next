package host

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/attachmentcleanup"
	"github.com/ybochuan/LanRAG-Next/extensions/attachmentworkbench"
	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/cleanup"
	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/ingest"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/management"
	extmcp "github.com/ybochuan/LanRAG-Next/extensions/mcp"
	"github.com/ybochuan/LanRAG-Next/extensions/outbox"
	"github.com/ybochuan/LanRAG-Next/extensions/parser"
	"github.com/ybochuan/LanRAG-Next/extensions/parser/attachment"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/retention"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/review"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type hostApplication struct {
	server  *http.Server
	workers []hostWorker
	db      *store.DB
	writer  *taggov.Writer
	parser  *parser.NativeHandler
}

func (a *hostApplication) close() error {
	if a.parser != nil {
		a.parser.Close()
	}
	if a.writer != nil {
		a.writer.Close()
	}
	if a.db != nil && a.db.Close() != nil {
		return errors.New("extension database close failed")
	}
	return nil
}

type workerDependencies struct {
	upstream        *weknora.Client
	sources         *lineage.Registry
	business        *business.Service
	runs            *provenance.Runs
	ledger          *provenance.Ledger
	tagHealth       management.TagHealth
	feedback        *feedbackNotifier
	machine         *lifecycle.Machine
	lifecycleScopes []lifecycle.PolicyScope
	proofScopes     []provenance.Scope
	outboxSnapshot  hostOutboxSnapshotFunc
	ingestWake      chan struct{}
	reconciler      *ingest.Reconciler
	managedTags     *taggov.ManagedStore
}

func buildApplication(ctx context.Context, cfg Config, supervisor *workerSupervisor) (_ *hostApplication, err error) {
	cfg.KnowledgeBaseIDs = append([]string(nil), cfg.KnowledgeBaseIDs...)
	app := &hostApplication{}
	defer func() {
		if err != nil {
			err = errors.Join(err, app.close())
		}
	}()
	var governance workerDependencies
	if cfg.Mode == "worker" {
		governance, err = app.buildWorkerDependencies(ctx, cfg, supervisor.report)
		if err != nil {
			return nil, err
		}
	}
	importer, err := app.buildParser(ctx, cfg, governance, supervisor.report)
	if err != nil {
		return nil, err
	}
	services := bridge.Services{
		Metrics:         supervisor.metrics.handler(governance.outboxSnapshot),
		DegradedWorkers: supervisor.degradedWorkers,
		Ready: func(ctx context.Context) bool {
			if !supervisor.ready.Load() || app.db == nil {
				return false
			}
			return app.db.View(ctx, func(tx *sql.Tx) error {
				var one int
				return tx.QueryRowContext(ctx, "SELECT 1").Scan(&one)
			}) == nil && supervisor.ready.Load()
		},
	}
	if app.parser != nil {
		services.Parser = app.parser
		services.ParserReadTimeout = cfg.Parser.BulkTimeout
	}
	correctionKBs := cfg.CorrectionKBIDs
	if correctionKBs == nil {
		correctionKBs = cfg.KnowledgeBaseIDs
	}
	manager := management.New(app.db, cfg.ManagementKey, governance.lifecycleScopes)
	if cfg.Mode == "worker" {
		if cfg.IngestEventKey != "" {
			services.IngestEvent = &bridge.IngestHandler{Key: cfg.IngestEventKey, TenantID: cfg.TenantID,
				KnowledgeBaseIDs: cfg.KnowledgeBaseIDs, Events: ingest.NewEventStore(app.db), Reconcile: governance.ingestWake}
		}
		if err := app.wireGovernance(cfg, governance, correctionKBs, importer, &services, manager, supervisor.report); err != nil {
			return nil, err
		}
		if err := governance.machine.Sweep(ctx, governance.lifecycleScopes); err != nil {
			return nil, errors.New("initial lifecycle scan failed; Host not ready")
		}
	}
	proofs := provenance.NewHTTPServer(governance.runs, governance.ledger, cfg.ManagementKey, governance.proofScopes).WithCorrectionKBs(correctionKBs)
	if cfg.BeforeGenerateKey != "" {
		proofs.WithBeforeGenerateKey(cfg.BeforeGenerateKey)
	}
	if cfg.Mode == "worker" {
		if governance.runs == nil || governance.ledger == nil {
			return nil, errors.New("before-generate dependencies unavailable; Host not ready")
		}
		if cfg.ManagementKey != "" && cfg.BeforeGenerateKey == "" {
			supervisor.report("host_hook_credentials_legacy")
		}
		services.BeforeGenerate = proofs
	}
	app.server = bridge.NewServerWithServices(services)
	original := app.server.Handler
	app.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/provenance/") || r.URL.Path == "/bridge/check-evidence-slice":
			proofs.ServeHTTP(w, r)
		case r.URL.Path == "/management/lifecycle" || r.URL.Path == "/management/attachment-upload":
			manager.ServeHTTP(w, r)
		default:
			original.ServeHTTP(w, r)
		}
	})
	return app, nil
}

func (a *hostApplication) buildWorkerDependencies(ctx context.Context, cfg Config, report func(string)) (g workerDependencies, err error) {
	client, err := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
	if err != nil {
		return g, errors.New("worker client initialization failed")
	}
	g.upstream = client
	openStore := store.OpenDurable
	if cfg.SharedDB {
		openStore = store.OpenSharedDurable
	}
	a.db, err = openStore(ctx, cfg.DBPath)
	if err != nil {
		if ctx.Err() != nil {
			return g, ctx.Err()
		}
		return g, databaseInitializationError(err)
	}
	reader, err := lineage.NewHTTPReader(client, cfg.KnowledgeBaseIDs)
	if err != nil {
		return g, errors.New("source reader initialization failed")
	}
	g.sources = lineage.NewRegistry(a.db, reader)
	g.business = business.New(a.db, g.sources, time.Now).WithRemote(business.NewNativePublisher(client)).WithFamilyEmbedder(cfg.FamilyEmbedder)
	// The source authority checks native freshness; durable runs supply the copy authority.
	authority := lineage.NewAuthority(g.sources, nil)
	g.runs = provenance.NewRuns(a.db, lineage.NewComponentVerifier(reader, g.sources), authority, []byte(cfg.ManagementKey))
	g.ledger = provenance.New(a.db, lineage.NewAuthority(g.sources, g.runs))
	apiStore := taggov.NewHTTPStore(client)
	g.tagHealth = taggov.NewPreconditioner(apiStore)
	var writerStore taggov.Store = apiStore
	var catalog taggov.Catalog = apiStore
	var tagRollout *nativeTagRollout
	if cfg.NativeTagWriteKey != "" {
		managed := taggov.NewManagedStore(apiStore, a.db, cfg.NativeTagWriteKey)
		g.managedTags = managed
		writerStore, catalog = managed, managed
		precondition := taggov.NewManagedPreconditioner(a.db, cfg.NativeDBPath)
		g.tagHealth = precondition
		tagRollout = newNativeTagRollout(cfg, a.db, managed, precondition, report)
		tagRollout = tagRollout.withAttachmentBackfill(taggov.NewAttachmentBackfiller(managed, a.db, client, report))
		a.workers = append(a.workers, hostWorker{name: "native_tag_directory", run: periodicWorker(2*time.Second, tagRollout.initialize)})
	}
	a.writer, err = taggov.NewWriter(writerStore, 64)
	if err != nil {
		return g, errors.New("tag writer initialization failed")
	}
	source, err := ingest.NewHTTPSource(client, 50)
	if err != nil {
		return g, errors.New("reconciliation source initialization failed")
	}
	g.machine = lifecycle.NewMachine(a.db, time.Now)
	if cfg.IngestEventKey != "" {
		g.ingestWake = make(chan struct{}, 1)
	}
	reconcile := &ingest.Reconciler{
		Source: source, Sink: ingest.NewLifecycleObserver(a.db, time.Now), Interval: cfg.ReconcileInterval,
		Ready: client.Health, Wake: g.ingestWake, Report: func(err error) { report(err.Error()) },
	}
	g.reconciler = reconcile
	projector := taggov.NewProjector(a.db, lifecycle.NewStore(a.db), taggov.NewMapping(a.db, catalog), a.writer)
	reviewService := review.NewService(a.db, time.Now)
	alert := newReviewNotifier(cfg.UpstreamURL, cfg.ManagementKey)
	g.feedback = newFeedbackNotifier(cfg.UpstreamURL, cfg.ManagementKey)
	alertHandler := reviewService.Handler(func(ctx context.Context, event review.Alert) error {
		// Delivery runs outside the outbox transaction so a slow Core cannot stall projection.
		if alert != nil {
			alert.Signal(ctx, event)
		}
		report(review.SignalCode)
		return nil
	})
	var scopes []ingest.Scope
	var allowed []outbox.Scope
	for _, kb := range cfg.KnowledgeBaseIDs {
		scopes = append(scopes, ingest.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
		allowed = append(allowed, outbox.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
		g.lifecycleScopes = append(g.lifecycleScopes, lifecycle.PolicyScope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
		g.proofScopes = append(g.proofScopes, provenance.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
	}
	tagHandler := projector.Handle
	if tagRollout != nil {
		tagHandler = tagRollout.guard(tagHandler)
	}
	worker := &outbox.Worker{
		Store: outbox.NewStore(a.db), Handler: projectionDispatcher(tagHandler, alertHandler),
		Lease: cfg.Lease, RetryDelay: cfg.RetryDelay, MaxAttempts: cfg.MaxAttempts, PollInterval: cfg.PollInterval,
		Scopes: allowed, Report: func(error) { report("projection_failed") },
	}
	if tagRollout != nil {
		worker.RestrictedProjections = []string{"tag_projection", taggov.FamilyProjectionType, taggov.RelationProjectionType}
		worker.ReadyScopes = tagRollout.readyScopes
	}
	g.outboxSnapshot = newHostOutboxSnapshot(worker.Store, allowed, time.Now)
	a.workers = append(a.workers,
		hostWorker{name: "reconciliation", critical: true, run: func(ctx context.Context) error { return reconcile.Run(ctx, scopes) }},
		hostWorker{name: "outbox", critical: true, run: worker.Run},
		hostWorker{name: "business_deadlines", critical: true, run: businessDeadlineWorker(g.business, g.proofScopes, report)},
		hostWorker{name: "lifecycle_dependencies", critical: true, run: func(ctx context.Context) error {
			return runDependencyDaily(ctx, a.db, g.sources, g.machine, g.lifecycleScopes, report)
		}},
		hostWorker{name: "review_scan", run: func(ctx context.Context) error {
			return reviewService.RunDaily(ctx, g.lifecycleScopes, func(err error) { report("review_scan_failed phase=" + review.ScanFailurePhase(err)) })
		}},
		hostWorker{name: "family_suggestions", run: func(ctx context.Context) error {
			return g.business.RunFamilySuggestionScans(ctx, g.proofScopes, func(error) { report("family_suggestion_scan_failed") })
		}},
	)
	if alert != nil {
		a.addNotifier("review_notification", alert.Run, report)
	}
	if g.feedback != nil {
		a.addNotifier("feedback_notification", g.feedback.Run, report)
	}
	return g, nil
}

func (a *hostApplication) buildParser(ctx context.Context, cfg Config, g workerDependencies, report func(string)) (*attachment.Importer, error) {
	if cfg.Parser == nil {
		return nil, nil
	}
	pc := *cfg.Parser
	pc.Report = report
	if cfg.Mode == "worker" {
		client, err := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
		if err != nil {
			return nil, err
		}
		pc.Attachments = attachment.NewImporter(client, cfg.KnowledgeBaseIDs)
		if g.managedTags != nil {
			pc.Attachments = pc.Attachments.WithTagger(g.managedTags)
		}
	}
	var err error
	if a.db == nil {
		a.db, err = store.OpenDurable(ctx, filepath.Join(pc.ArtifactRoot, ".parser-state.sqlite"))
		if err != nil {
			return nil, errors.New("parser database initialization failed")
		}
	}
	if pc.Attachments != nil {
		pc.Attachments.WithSemantics(a.db)
	}
	a.parser, err = parser.NewPersistentNativeHandler(pc, a.db)
	if err != nil {
		return nil, errors.New("native parser initialization failed")
	}
	return pc.Attachments, nil
}

func (a *hostApplication) wireGovernance(cfg Config, g workerDependencies, correctionKBs []string, importer *attachment.Importer, services *bridge.Services, manager *management.Server, report func(string)) error {
	policy, err := retrieval.NewPolicy(a.db, cfg.TenantID, cfg.KnowledgeBaseIDs)
	if err != nil {
		return errors.New("retrieval policy initialization failed")
	}
	client, err := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
	if err != nil {
		return err
	}
	policy.WithSources(g.sources).WithAttachments(client).WithAttachmentRelations(g.business)
	if importer == nil {
		importer = attachment.NewImporter(client, cfg.KnowledgeBaseIDs).WithSemantics(a.db)
	}
	if g.managedTags != nil {
		importer = importer.WithTagger(g.managedTags)
	}
	attachments := attachmentworkbench.New(a.db, client, importer).WithRelations(g.business)
	if g.managedTags != nil {
		attachments = attachments.WithTagger(g.managedTags)
	}
	var attachmentScopes []attachmentworkbench.Scope
	for _, scope := range g.lifecycleScopes {
		attachmentScopes = append(attachmentScopes, attachmentworkbench.Scope{Tenant: scope.TenantID, KB: scope.KnowledgeBaseID})
	}
	if notifier := newAttachmentNotifier(cfg.UpstreamURL, cfg.ManagementKey, cfg.DBPath, attachments, attachmentScopes); notifier != nil {
		a.addNotifier("attachment_notification", notifier.Run, report)
	}
	services.MCP = &extmcp.Server{DB: a.db, Client: client, Policy: policy, Key: cfg.ManagementKey, Tenant: cfg.TenantID, KBs: cfg.KnowledgeBaseIDs, NativeDBPath: cfg.NativeDBPath}
	services.AfterRetrieve = &bridge.AttachmentHandler{Key: cfg.ManagementKey, Policy: policy}
	correctionService := corrections.New(a.db, time.Now)
	correctionKey := cfg.CorrectionSourcesKey
	if correctionKey == "" {
		correctionKey = cfg.ManagementKey // Compatibility for manually configured deployments.
	}
	services.CorrectionSources = &bridge.CorrectionSourcesHandler{Key: correctionKey, TenantID: cfg.TenantID, KnowledgeBaseIDs: cfg.KnowledgeBaseIDs, EnabledKnowledgeBaseIDs: correctionKBs, Corrections: correctionService}
	services.BeforeRetrieve, err = bridge.NewRetrieveHandler(cfg.TenantID, cfg.KnowledgeBaseIDs, policy)
	if err != nil {
		return errors.New("retrieval handler initialization failed")
	}
	manager.WithTagHealth(g.tagHealth).WithReconciliationProgress(g.reconciler.Progress).WithSources(g.sources).WithBusiness(g.business).WithAttachments(attachments).WithFeedbackNotifier(g.feedback.Signal)
	manager.WithNativeSQLite(cfg.NativeDBPath, g.upstream.DocumentTitles)
	manager.WithRenditions(lineage.NewRenditions(g.sources, g.upstream.OriginalSHA256))
	if cfg.NativeDBPath != "" {
		a.wireCleanup(cfg, g.upstream, client, services, manager, report)
		if cfg.ManagementKey != "" {
			services.ResolveTagScope, err = bridge.NewTagScopeHandler(cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.ManagementKey,
				taggov.RetrievalScope{DB: a.db, NativePath: cfg.NativeDBPath})
			if err != nil {
				return err
			}
		}
	}
	a.workers = append(a.workers,
		hostWorker{name: "correction_projection", run: correctionProjectionWorker(cfg, correctionService, g.lifecycleScopes, report)},
		hostWorker{name: "attachment_titles", run: periodicWorker(5*time.Second, func(ctx context.Context) {
			if err := attachments.SyncTitles(ctx); err != nil && ctx.Err() == nil {
				report("attachment_title_sync_failed")
			}
		})},
	)
	return nil
}

func (a *hostApplication) wireCleanup(cfg Config, upstream, client *weknora.Client, services *bridge.Services, manager *management.Server, report func(string)) {
	attachmentCleanup := attachmentcleanup.New(a.db, cfg.NativeDBPath, cfg.TenantID, cfg.KnowledgeBaseIDs, client.DeleteAttachment, cfg.RetryDelay)
	attachmentCleanup.WithResourceReclaimer(func(ctx context.Context, kb, doc, hash, resources string) (string, error) {
		return client.ReclaimDeletedAttachment(ctx, cfg.ManagementKey, kb, doc, hash, resources)
	})
	services.BeforeAttachmentDelete = &bridge.AttachmentDeleteHandler{Key: cfg.ManagementKey, Cleanup: attachmentCleanup}
	cleanupService := cleanup.New(a.db, cfg.NativeDBPath, cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.CleanupRetention, cfg.CleanupAuto).WithReady(upstream.Health)
	notifier := newCleanupNotifier(cfg.UpstreamURL, cfg.ManagementKey)
	cleanupService.WithNotifier(notifier.Signal)
	manager.WithCleanup(cleanupService)
	if notifier != nil {
		a.addNotifier("cleanup_notification", notifier.Run, report)
	}
	retentionService := retention.New(a.db, cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.EvidenceRetention).WithReady(upstream.Health)
	a.workers = append(a.workers,
		hostWorker{name: "attachment_cleanup", critical: true, run: func(ctx context.Context) error {
			return attachmentCleanup.Run(ctx, cfg.PollInterval, func(error) { report("attachment_cleanup_retry") })
		}},
		hostWorker{name: "cleanup_scan", critical: true, run: func(ctx context.Context) error {
			return cleanupService.Run(ctx, cfg.CleanupInterval, func(error) { report("cleanup_scan_failed") })
		}},
		hostWorker{name: "evidence_retention", critical: true, run: func(ctx context.Context) error {
			return retentionService.Run(ctx, cfg.EvidenceInterval, func(error) { report("evidence_retention_failed") })
		}},
	)
}
