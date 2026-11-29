package host

import (
	"context"
	"path/filepath"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

func (a *hostApplication) addNotifier(name string, run func(context.Context, func(string)), report func(string)) {
	a.workers = append(a.workers, hostWorker{name: name, run: func(ctx context.Context) error {
		run(ctx, report)
		return ctx.Err()
	}})
}

func periodicWorker(interval time.Duration, work func(context.Context)) func(context.Context) error {
	return func(ctx context.Context) error {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			work(ctx)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
		return ctx.Err()
	}
}

func correctionProjectionWorker(cfg Config, service *corrections.Service, scopes []lifecycle.PolicyScope, report func(string)) func(context.Context) error {
	dir := cfg.CorrectionDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(cfg.DBPath), "corrections")
	}
	return periodicWorker(5*time.Second, func(ctx context.Context) {
		for _, scope := range scopes {
			if err := service.Project(ctx, dir, corrections.Scope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID}); err != nil && ctx.Err() == nil {
				report("correction_projection_failed")
			}
		}
	})
}

func businessDeadlineWorker(service *business.Service, scopes []provenance.Scope, report func(string)) func(context.Context) error {
	return periodicWorker(time.Second, func(ctx context.Context) {
		if err := service.SweepRepeals(ctx, scopes); err != nil && ctx.Err() == nil {
			report("repeal_scan_failed")
		}
		if err := service.SweepFamilyReplacements(ctx, scopes); err != nil && ctx.Err() == nil {
			report("family_replacement_scan_failed")
		}
		if err := service.SweepFeedbackActivations(ctx, scopes); err != nil && ctx.Err() == nil {
			report("feedback_activation_scan_failed")
		}
	})
}
