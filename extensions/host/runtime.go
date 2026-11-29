package host

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

// Run is the production entry: bind the fixed IPv4 loopback before opening a DB
// or starting work. A second instance cannot start another projection writer.
func Run(ctx context.Context, cfg Config, report func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	l, err := net.Listen("tcp4", bridge.Address)
	if err != nil {
		return errors.New("extension host loopback listener unavailable")
	}
	return Serve(ctx, cfg, l, report)
}

// Serve owns the listener and all component lifetimes. A custom ephemeral port
// supports isolated tests; only an IPv4 127.0.0.1 listener is accepted. Reporter
// receives fixed non-sensitive event codes, may run concurrently, and must return
// promptly. ShutdownTimeout bounds HTTP drain; tasks honor cancellation and are
// joined before closing their Writer/DB, never forcibly abandoning a transaction.
func Serve(ctx context.Context, cfg Config, l net.Listener, report func(string)) (result error) {
	if l == nil {
		return errors.New("host listener required")
	}
	defer l.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || addr.IP.To4() == nil {
		return errors.New("host requires IPv4 127.0.0.1 listener")
	}
	if report == nil {
		return errors.New("host event reporter required")
	}
	metricsCollector := newHostMetrics()
	originalReport := report
	report = func(code string) {
		metricsCollector.record(code)
		originalReport(code)
	}
	cfg.KnowledgeBaseIDs = append([]string(nil), cfg.KnowledgeBaseIDs...)
	var db *store.DB
	var writer *taggov.Writer
	var metricsHandler http.Handler
	started := false
	defer func() {
		if writer != nil {
			writer.Close()
		}
		if db != nil {
			if err := db.Close(); err != nil {
				result = errors.Join(result, errors.New("extension database close failed"))
			}
		}
		if started {
			report("host_stopped")
		}
	}()
	// Set in worker mode; the notifiers drain alerts outside their write transactions.
	var alertNotifier *reviewNotifier
	var cleanupNotifier *cleanupNotifier
	var feedbackNotifier *feedbackNotifier
	var attachmentNotifier *attachmentNotifier
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var reconcile *ingest.Reconciler
	var worker *outbox.Worker
	var machine *lifecycle.Machine
	var reviewService *review.Service
	var sourceRegistry *lineage.Registry
	var sourceRuns *provenance.Runs
	var sourceLedger *provenance.Ledger
	var businessService *business.Service
	var upstream *weknora.Client
	var attachmentCleanup *attachmentcleanup.Service
	var workbenchAttachments *attachmentworkbench.Service
	var workbenchImporter *attachment.Importer
	var cleanupService *cleanup.Service
	var retentionService *retention.Service
	var tagHealth *taggov.Preconditioner
	var scopes []ingest.Scope
	if cfg.Mode == "worker" {
		client, err := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
		if err != nil {
			return errors.New("worker client initialization failed")
		}
		upstream = client
		openStore := store.OpenDurable
		if cfg.SharedDB {
			openStore = store.OpenSharedDurable
		}
		db, err = openStore(runCtx, cfg.DBPath)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return databaseInitializationError(err)
		}
		reader, err := lineage.NewHTTPReader(client, cfg.KnowledgeBaseIDs)
		if err != nil {
			return errors.New("source reader initialization failed")
		}
		sourceRegistry = lineage.NewRegistry(db, reader)
		businessService = business.New(db, sourceRegistry, time.Now).WithRemote(business.NewNativePublisher(client)).
			WithFamilyEmbedder(cfg.FamilyEmbedder)
		// Production proofs use real native components. A nil sealed provider is
		// used only for source freshness; run facts provide the copy authority.
		sourceAuthority := lineage.NewAuthority(sourceRegistry, nil)
		sourceRuns = provenance.NewRuns(db, lineage.NewComponentVerifier(reader, sourceRegistry), sourceAuthority, []byte(cfg.ManagementKey))
		sourceLedger = provenance.New(db, lineage.NewAuthority(sourceRegistry, sourceRuns))
		apiStore := taggov.NewHTTPStore(client)
		tagHealth = taggov.NewPreconditioner(apiStore)
		writer, err = taggov.NewWriter(apiStore, 64)
		if err != nil {
			return errors.New("tag writer initialization failed")
		}
		source, err := ingest.NewHTTPSource(client, 50)
		if err != nil {
			return errors.New("reconciliation source initialization failed")
		}
		machine = lifecycle.NewMachine(db, time.Now)
		reconcile = &ingest.Reconciler{
			Source:   source,
			Sink:     ingest.NewLifecycleObserver(db, time.Now),
			Interval: cfg.ReconcileInterval,
			Ready:    client.Health,
			Report:   func(err error) { report(err.Error()) },
		}
		projector := taggov.NewProjector(db, lifecycle.NewStore(db), taggov.NewMapping(db, apiStore), writer)
		reviewService = review.NewService(db, time.Now)
		// New alerts are the only signal worth surfacing in the native bell.
		// Signal is non-blocking; delivery happens on a background worker outside
		// the review outbox transaction, so a slow Core never stalls projection.
		alertNotifier = newReviewNotifier(cfg.UpstreamURL, cfg.ManagementKey)
		feedbackNotifier = newFeedbackNotifier(cfg.UpstreamURL, cfg.ManagementKey)
		alertHandler := reviewService.Handler(func(ctx context.Context, a review.Alert) error {
			if alertNotifier != nil {
				alertNotifier.Signal(ctx, a)
			}
			report(review.SignalCode)
			return nil
		})
		allowed := make([]outbox.Scope, 0, len(cfg.KnowledgeBaseIDs))
		for _, kb := range cfg.KnowledgeBaseIDs {
			scopes = append(scopes, ingest.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
			allowed = append(allowed, outbox.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb})
		}
		worker = &outbox.Worker{Store: outbox.NewStore(db), Handler: projectionDispatcher(projector.Handle, alertHandler), Lease: cfg.Lease, RetryDelay: cfg.RetryDelay, MaxAttempts: cfg.MaxAttempts, PollInterval: cfg.PollInterval, Scopes: allowed, Report: func(error) { report("projection_failed") }}
		metricsHandler = metricsCollector.handler(newHostOutboxSnapshot(worker.Store, allowed, time.Now))
	}
	var native *parser.NativeHandler
	var err error
	if cfg.Parser != nil {
		parserCfg := *cfg.Parser
		parserCfg.Report = report
		if cfg.Mode == "worker" {
			client, e := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
			if e != nil {
				return e
			}
			parserCfg.Attachments = attachment.NewImporter(client, cfg.KnowledgeBaseIDs)
		}
		if db == nil {
			db, err = store.OpenDurable(runCtx, filepath.Join(parserCfg.ArtifactRoot, ".parser-state.sqlite"))
			if err != nil {
				return errors.New("parser database initialization failed")
			}
		}
		if parserCfg.Attachments != nil {
			parserCfg.Attachments.WithSemantics(db)
			workbenchImporter = parserCfg.Attachments
		}
		native, err = parser.NewPersistentNativeHandler(parserCfg, db)
		if err != nil {
			return errors.New("native parser initialization failed")
		}
		defer native.Close()
	}
	if metricsHandler == nil {
		metricsHandler = metricsCollector.handler(nil)
	}
	services := bridge.Services{Metrics: metricsHandler}
	var correctionService *corrections.Service
	correctionKBs := cfg.CorrectionKBIDs
	if correctionKBs == nil {
		correctionKBs = cfg.KnowledgeBaseIDs
	}
	var localReady atomic.Bool
	defer localReady.Store(false)
	services.Ready = func(ctx context.Context) bool {
		if !localReady.Load() || db == nil {
			return false
		}
		return db.View(ctx, func(tx *sql.Tx) error { var one int; return tx.QueryRowContext(ctx, "SELECT 1").Scan(&one) }) == nil
	}
	if cfg.Mode == "worker" {
		policy, err := retrieval.NewPolicy(db, cfg.TenantID, cfg.KnowledgeBaseIDs)
		if err != nil {
			return errors.New("retrieval policy initialization failed")
		}
		policy.WithSources(sourceRegistry)
		attachmentSource, err := weknora.NewClient(cfg.UpstreamURL, cfg.APIKey, cfg.TenantID)
		if err != nil {
			return err
		}
		policy.WithAttachments(attachmentSource)
		policy.WithAttachmentRelations(businessService)
		if workbenchImporter == nil {
			workbenchImporter = attachment.NewImporter(attachmentSource, cfg.KnowledgeBaseIDs).WithSemantics(db)
		}
		workbenchAttachments = attachmentworkbench.New(db, attachmentSource, workbenchImporter).WithRelations(businessService)
		attachmentScopes := make([]attachmentworkbench.Scope, 0, len(scopes))
		for _, scope := range scopes {
			attachmentScopes = append(attachmentScopes, attachmentworkbench.Scope{Tenant: scope.TenantID, KB: scope.KnowledgeBaseID})
		}
		attachmentNotifier = newAttachmentNotifier(cfg.UpstreamURL, cfg.ManagementKey, workbenchAttachments, attachmentScopes)
		services.MCP = &extmcp.Server{DB: db, Client: attachmentSource, Policy: policy, Key: cfg.ManagementKey, Tenant: cfg.TenantID, KBs: cfg.KnowledgeBaseIDs, NativeDBPath: cfg.NativeDBPath}
		services.AfterRetrieve = &bridge.AttachmentHandler{Key: cfg.ManagementKey, Policy: policy}
		correctionService = corrections.New(db, time.Now)
		correctionKey := cfg.CorrectionSourcesKey
		if correctionKey == "" {
			correctionKey = cfg.ManagementKey // Compatibility for manually configured deployments.
		}
		services.CorrectionSources = &bridge.CorrectionSourcesHandler{Key: correctionKey, TenantID: cfg.TenantID, KnowledgeBaseIDs: cfg.KnowledgeBaseIDs, EnabledKnowledgeBaseIDs: correctionKBs, Corrections: correctionService}
		if cfg.NativeDBPath != "" {
			attachmentCleanup = attachmentcleanup.New(db, cfg.NativeDBPath, cfg.TenantID, cfg.KnowledgeBaseIDs, attachmentSource.DeleteAttachment, cfg.RetryDelay)
			attachmentCleanup.WithResourceReclaimer(func(ctx context.Context, kb, doc, hash, resources string) (string, error) {
				return attachmentSource.ReclaimDeletedAttachment(ctx, cfg.ManagementKey, kb, doc, hash, resources)
			})
			services.BeforeAttachmentDelete = &bridge.AttachmentDeleteHandler{Key: cfg.ManagementKey, Cleanup: attachmentCleanup}
			cleanupService = cleanup.New(db, cfg.NativeDBPath, cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.CleanupRetention, cfg.CleanupAuto).WithReady(upstream.Health)
			cleanupNotifier = newCleanupNotifier(cfg.UpstreamURL, cfg.ManagementKey)
			cleanupService.WithNotifier(cleanupNotifier.Signal)
			retentionService = retention.New(db, cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.EvidenceRetention).WithReady(upstream.Health)
		}
		services.BeforeRetrieve, err = bridge.NewRetrieveHandler(cfg.TenantID, cfg.KnowledgeBaseIDs, policy)
		if err != nil {
			return errors.New("retrieval handler initialization failed")
		}
		if cfg.NativeDBPath != "" && cfg.ManagementKey != "" {
			services.ResolveTagScope, err = bridge.NewTagScopeHandler(cfg.TenantID, cfg.KnowledgeBaseIDs, cfg.ManagementKey,
				taggov.RetrievalScope{DB: db, NativePath: cfg.NativeDBPath})
			if err != nil {
				return err
			}
		}
	}
	if native != nil {
		services.Parser = native
		services.ParserReadTimeout = cfg.Parser.BulkTimeout
	}
	lifecycleScopes := make([]lifecycle.PolicyScope, 0, len(scopes))
	for _, scope := range scopes {
		lifecycleScopes = append(lifecycleScopes, lifecycle.PolicyScope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID})
	}
	if machine != nil {
		if err := machine.Sweep(runCtx, lifecycleScopes); err != nil {
			return errors.New("initial lifecycle scan failed; Host not ready")
		}
	}
	proofScopes := make([]provenance.Scope, 0, len(scopes))
	for _, scope := range scopes {
		proofScopes = append(proofScopes, provenance.Scope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID})
	}
	proofs := provenance.NewHTTPServer(sourceRuns, sourceLedger, cfg.ManagementKey, proofScopes).WithCorrectionKBs(correctionKBs)
	if cfg.BeforeGenerateKey != "" {
		proofs.WithBeforeGenerateKey(cfg.BeforeGenerateKey)
	}
	if cfg.Mode == "worker" {
		if sourceRuns == nil || sourceLedger == nil {
			return errors.New("before-generate dependencies unavailable; Host not ready")
		}
		if cfg.ManagementKey != "" && cfg.BeforeGenerateKey == "" {
			report("host_hook_credentials_legacy")
		}
		services.BeforeGenerate = proofs
	}
	server := bridge.NewServerWithServices(services)
	{
		original := server.Handler
		manager := management.New(db, cfg.ManagementKey, lifecycleScopes).WithTagHealth(tagHealth).WithSources(sourceRegistry).WithBusiness(businessService).WithCleanup(cleanupService).WithAttachments(workbenchAttachments).WithFeedbackNotifier(feedbackNotifier.Signal)
		if upstream != nil {
			manager.WithNativeSQLite(cfg.NativeDBPath, upstream.DocumentTitles)
			manager.WithRenditions(lineage.NewRenditions(sourceRegistry, upstream.OriginalSHA256))
		}
		server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/provenance/") {
				proofs.ServeHTTP(w, r)
				return
			}
			if r.URL.Path == "/management/lifecycle" || r.URL.Path == "/management/attachment-upload" {
				manager.ServeHTTP(w, r)
				return
			}
			original.ServeHTTP(w, r)
		})
	}
	serveResult := make(chan error, 1)
	go func() { serveResult <- server.Serve(l) }()
	var tasks sync.WaitGroup
	backgroundResult := make(chan error, 16)
	launch := func(fn func(context.Context) error) {
		tasks.Add(1)
		go func() { defer tasks.Done(); backgroundResult <- fn(runCtx) }()
	}
	if correctionService != nil {
		dir := cfg.CorrectionDir
		if dir == "" {
			dir = filepath.Join(filepath.Dir(cfg.DBPath), "corrections")
		}
		launch(func(ctx context.Context) error {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				for _, scope := range lifecycleScopes {
					if err := correctionService.Project(ctx, dir, corrections.Scope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID}); err != nil && ctx.Err() == nil {
						report("correction_projection_failed")
					}
				}
				select {
				case <-ctx.Done():
					return nil
				case <-ticker.C:
				}
			}
		})
	}
	if workbenchAttachments != nil {
		launch(func(ctx context.Context) error {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				if err := workbenchAttachments.SyncTitles(ctx); err != nil && ctx.Err() == nil {
					report("attachment_title_sync_failed")
				}
				select {
				case <-ctx.Done():
					return nil
				case <-ticker.C:
				}
			}
		})
	}
	if alertNotifier != nil {
		launch(func(ctx context.Context) error { alertNotifier.Run(ctx, report); return nil })
	}
	if attachmentNotifier != nil {
		launch(func(ctx context.Context) error { attachmentNotifier.Run(ctx, report); return nil })
	}
	if feedbackNotifier != nil {
		launch(func(ctx context.Context) error { feedbackNotifier.Run(ctx, report); return nil })
	}
	if reconcile != nil {
		businessScopes := make([]provenance.Scope, 0, len(scopes))
		for _, scope := range scopes {
			businessScopes = append(businessScopes, provenance.Scope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID})
		}
		launch(func(ctx context.Context) error { return reconcile.Run(ctx, scopes) })
		launch(worker.Run)
		launch(func(ctx context.Context) error {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				if err := businessService.SweepRepeals(ctx, businessScopes); err != nil && ctx.Err() == nil {
					report("repeal_scan_failed")
				}
				if err := businessService.SweepFamilyReplacements(ctx, businessScopes); err != nil && ctx.Err() == nil {
					report("family_replacement_scan_failed")
				}
				if err := businessService.SweepFeedbackActivations(ctx, businessScopes); err != nil && ctx.Err() == nil {
					report("feedback_activation_scan_failed")
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
				}
			}
		})
		launch(func(ctx context.Context) error {
			return runDependencyDaily(ctx, db, sourceRegistry, machine, lifecycleScopes, report)
		})
		launch(func(ctx context.Context) error {
			return reviewService.RunDaily(ctx, lifecycleScopes, func(error) { report("review_scan_failed") })
		})
		launch(func(ctx context.Context) error {
			return businessService.RunFamilySuggestionScans(ctx, businessScopes, func(error) { report("family_suggestion_scan_failed") })
		})
	}
	if attachmentCleanup != nil {
		launch(func(ctx context.Context) error {
			return attachmentCleanup.Run(ctx, cfg.PollInterval, func(error) { report("attachment_cleanup_retry") })
		})
	}
	if cleanupNotifier != nil {
		launch(func(ctx context.Context) error { cleanupNotifier.Run(ctx, report); return nil })
	}
	if cleanupService != nil {
		launch(func(ctx context.Context) error {
			return cleanupService.Run(ctx, cfg.CleanupInterval, func(error) { report("cleanup_scan_failed") })
		})
	}
	if retentionService != nil {
		launch(func(ctx context.Context) error {
			return retentionService.Run(ctx, cfg.EvidenceInterval, func(error) { report("evidence_retention_failed") })
		})
	}
	started = true
	localReady.Store(cfg.Mode == "worker")
	if cfg.Mode == "worker" {
		report("host_workers_started")
	} else {
		report("host_probe_started")
	}
	serverReturned := false
	select {
	case <-ctx.Done():
	case <-serveResult:
		serverReturned = true
		if ctx.Err() == nil {
			result = errors.New("extension HTTP server stopped unexpectedly")
		}
	case <-backgroundResult:
		if ctx.Err() == nil {
			result = errors.New("extension background service stopped unexpectedly")
		}
	}
	localReady.Store(false)
	cancel()
	drainCtx, stopDrain := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
	defer stopDrain()
	if err := server.Shutdown(drainCtx); err != nil {
		_ = server.Close()
		result = errors.Join(result, errors.New("extension HTTP shutdown deadline exceeded"))
	}
	if !serverReturned {
		<-serveResult
	}
	tasks.Wait()
	return result
}
