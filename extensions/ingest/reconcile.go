// Package ingest reconciles native ingest observations without changing core data.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// Scope identifies one configured source tenant and knowledge base.
type Scope struct {
	TenantID        uint64
	KnowledgeBaseID string
}

// Snapshot contains source processing facts, not an AgentRAG governance state.
type Snapshot struct {
	Scope
	DocumentID  string
	ParseStatus string
	UpdatedAt   time.Time
}

// Page uses NextPage=0 only when the source has completed the listing.
type Page struct {
	Documents []Snapshot
	NextPage  int
}

// Source lists a configured scope through the upstream public API.
type Source interface {
	List(context.Context, Scope, int) (Page, error)
}

// Observation explicitly distinguishes reconciliation from original pipeline events.
type Observation struct {
	Snapshot
	Origin     string
	ObservedAt time.Time
}

// Observer persists observations idempotently and decides whether facts changed.
// The durable implementation must use the Extension WriteExecutor/transaction.
type Observer interface {
	Observe(context.Context, Observation) error
}

const (
	ReconcileWaiting   = "waiting"
	ReconcileFailed    = "failed"
	ReconcileRecovered = "recovered"
)

// Notice is the safe, structured report emitted by a Reconciler. Error() is
// deliberately built only from codes and counters; the original error may
// contain credentials or URLs and is never included.
type Notice struct {
	Kind        string
	Code        string
	Consecutive int
	NextRetry   time.Time
}

func (n Notice) Error() string {
	switch n.Kind {
	case ReconcileWaiting:
		return fmt.Sprintf("reconciliation_waiting_for_core code=%s consecutive=%d next_retry=%s", n.Code, n.Consecutive, n.NextRetry.UTC().Format(time.RFC3339))
	case ReconcileRecovered:
		return "reconciliation_recovered"
	default:
		return fmt.Sprintf("reconciliation_failed code=%s consecutive=%d next_retry=%s", n.Code, n.Consecutive, n.NextRetry.UTC().Format(time.RFC3339))
	}
}

var defaultReconcileBackoff = []time.Duration{
	5 * time.Second,
	10 * time.Second,
	20 * time.Second,
	40 * time.Second,
	60 * time.Second,
}

// Reconciler serializes scans and reports transient failures before the next retry.
// It never infers deletion from absence or invents unobserved historical stages.
type Reconciler struct {
	Source      Source
	Sink        Observer
	Interval    time.Duration
	Ready       func(context.Context) error
	Backoff     []time.Duration
	Wake        <-chan struct{} // Coalesced event notifications only expedite healthy scans.
	Report      func(error)
	mu          sync.Mutex
	progressMu  sync.RWMutex
	progress    map[Scope]Progress
	coreWaiting Progress
}

// Progress describes completed native observation, not tag parity or Host readiness.
type Progress struct {
	State         string `json:"state"`
	Phase         string `json:"phase,omitempty"`
	LastSuccessAt string `json:"last_success_at,omitempty"`
	NextRetryAt   string `json:"next_retry_at,omitempty"`
}

// Progress returns only the requested scope's status. The global Core wait
// overrides current status without erasing its previous successful scan.
func (r *Reconciler) Progress(scope Scope) Progress {
	r.progressMu.RLock()
	defer r.progressMu.RUnlock()
	p := r.progress[scope]
	if p.State == "" {
		return Progress{State: "waiting"}
	}
	if r.coreWaiting.State != "" {
		waiting := r.coreWaiting
		waiting.LastSuccessAt = p.LastSuccessAt
		return waiting
	}
	return p
}

type observationError struct{ error }

func (e observationError) Unwrap() error { return e.error }

func progressTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (r *Reconciler) retryDelay(failures int) time.Duration {
	delays := r.Backoff
	if len(delays) == 0 {
		delays = defaultReconcileBackoff
	}
	index := failures - 1
	if index < 0 {
		index = 0
	}
	if index >= len(delays) {
		index = len(delays) - 1
	}
	return delays[index]
}

func reconcileErrorCode(err error) string {
	var upstream *weknora.UpstreamError
	if errors.As(err, &upstream) && upstream.Code != "" {
		return upstream.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return weknora.UpstreamTimeout
	}
	return "reconciliation_internal_error"
}

// waitFor reports whether an event advanced the next sweep. Events never
// advance a retry deadline for a failing library or an unavailable Core.
func waitFor(ctx context.Context, delay time.Duration, wake <-chan struct{}) (alive, advanced bool) {
	start := time.Now()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false, false
	case <-timer.C:
		return true, false
	case <-wake:
		alive, _ := waitFor(ctx, min(delay, 5*time.Second)-time.Since(start), nil)
		return alive, alive
	}
}

// Sweep validates every page before forwarding observations. A sink failure may
// leave a partial application, so observers must safely accept repeated scans.
func (r *Reconciler) Sweep(ctx context.Context, scope Scope) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Source == nil || r.Sink == nil || scope.TenantID == 0 || scope.KnowledgeBaseID == "" {
		return fmt.Errorf("reconciliation requires source, observer and valid scope")
	}
	var documents []Snapshot
	seen := make(map[string]bool)
	for page := 1; ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		result, err := r.Source.List(ctx, scope, page)
		if err != nil {
			return fmt.Errorf("reconcile page %d: %w", page, err)
		}
		if len(result.Documents) == 0 && result.NextPage != 0 {
			return fmt.Errorf("empty nonterminal reconciliation page %d", page)
		}
		for _, document := range result.Documents {
			if document.Scope != scope || document.DocumentID == "" || document.ParseStatus == "" || seen[document.DocumentID] {
				return fmt.Errorf("invalid or duplicate source document in reconciliation page %d", page)
			}
			seen[document.DocumentID] = true
			documents = append(documents, document)
		}
		if result.NextPage == 0 {
			break
		}
		if result.NextPage <= page {
			return fmt.Errorf("reconciliation pagination did not advance")
		}
		page = result.NextPage
	}
	if sink, ok := r.Sink.(observationBatchSink); ok {
		for offset := 0; offset < len(documents); offset += observationBatchSize {
			if err := ctx.Err(); err != nil {
				return err
			}
			part := documents[offset:min(offset+observationBatchSize, len(documents))]
			batch := make([]Observation, len(part))
			for i, doc := range part {
				batch[i] = Observation{Snapshot: doc, Origin: "reconcile", ObservedAt: time.Now().UTC()}
			}
			if err := sink.ObserveBatch(ctx, batch); err != nil {
				return observationError{fmt.Errorf("observe reconciled batch: %w", err)}
			}
		}
		return nil
	}
	for _, document := range documents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.Sink.Observe(ctx, Observation{Snapshot: document, Origin: "reconcile", ObservedAt: time.Now().UTC()}); err != nil {
			return observationError{fmt.Errorf("observe reconciled document: %w", err)}
		}
	}
	return nil
}

// Run waits for Core readiness, performs an immediate scan, then periodic scans
// until cancellation. Readiness is independent of Host /health so Host can start
// before Core without emitting a false reconciliation failure.
func (r *Reconciler) Run(ctx context.Context, scopes []Scope) error {
	if r.Interval <= 0 || r.Report == nil || r.Source == nil || r.Sink == nil || len(scopes) == 0 {
		return fmt.Errorf("reconciliation requires interval, error reporter, services and scopes")
	}
	type schedule struct {
		failures    int
		lastCode    string
		next        time.Time
		lastSuccess string
	}
	byScope := make(map[Scope]*schedule, len(scopes))
	progress := make(map[Scope]Progress, len(scopes))
	for _, scope := range scopes {
		byScope[scope] = &schedule{}
		progress[scope] = Progress{State: "waiting"}
	}
	r.progressMu.Lock()
	r.progress, r.coreWaiting = progress, Progress{}
	r.progressMu.Unlock()

	coreFailures, coreCode := 0, ""
	coreRecovered := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Ready != nil {
			if err := r.Ready(ctx); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				coreFailures++
				delay, code := r.retryDelay(coreFailures), reconcileErrorCode(err)
				next := time.Now().Add(delay)
				r.progressMu.Lock()
				r.coreWaiting = Progress{State: "core_waiting", Phase: "core", NextRetryAt: progressTime(next)}
				r.progressMu.Unlock()
				if code != coreCode {
					coreCode = code
					r.Report(Notice{Kind: ReconcileWaiting, Code: code, Consecutive: coreFailures, NextRetry: next})
				}
				if alive, _ := waitFor(ctx, time.Until(next), nil); !alive {
					return ctx.Err()
				}
				continue
			}
		}
		if coreFailures > 0 {
			coreRecovered = true
			coreFailures, coreCode = 0, ""
			r.progressMu.Lock()
			r.coreWaiting = Progress{}
			r.progressMu.Unlock()
		}

		due := time.Now()
		var next time.Time
		var wake <-chan struct{}
		for _, scope := range scopes {
			state := byScope[scope]
			if !state.next.After(due) {
				err := r.Sweep(ctx, scope)
				var update Progress
				var report *Notice
				now := time.Now()
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					state.failures++
					state.next = now.Add(r.retryDelay(state.failures))
					phase := "listing"
					var observing observationError
					if errors.As(err, &observing) {
						phase = "observing"
					}
					update = Progress{State: "retrying", Phase: phase, LastSuccessAt: state.lastSuccess, NextRetryAt: progressTime(state.next)}
					code := reconcileErrorCode(err)
					if code != state.lastCode {
						state.lastCode = code
						report = &Notice{Kind: ReconcileFailed, Code: code, Consecutive: state.failures, NextRetry: state.next}
					}
				} else {
					if state.failures != 0 || coreRecovered {
						report = &Notice{Kind: ReconcileRecovered}
						coreRecovered = false
					}
					state.failures, state.lastCode = 0, ""
					state.next = now.Add(r.Interval)
					state.lastSuccess = progressTime(now)
					update = Progress{State: "observed", LastSuccessAt: state.lastSuccess}
				}
				r.progressMu.Lock()
				r.progress[scope] = update
				r.progressMu.Unlock()
				if report != nil {
					r.Report(*report)
				}
			}
			if state.failures == 0 {
				wake = r.Wake
			}
			if next.IsZero() || state.next.Before(next) {
				next = state.next
			}
		}
		alive, advanced := waitFor(ctx, time.Until(next), wake)
		if !alive {
			return ctx.Err()
		}
		if advanced {
			for _, state := range byScope {
				if state.failures == 0 {
					state.next = time.Time{}
				}
			}
		}
	}
}
