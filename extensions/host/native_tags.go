package host

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/outbox"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type nativeTagScopeState uint8

const (
	tagDirectoryPending nativeTagScopeState = iota
	tagDirectoryReady
	tagDirectoryStopped
)

type nativeTagRollout struct {
	db           *store.DB
	managed      *taggov.ManagedStore
	precondition *taggov.ManagedPreconditioner
	report       func(string)
	scopes       []outbox.Scope
	mu           sync.Mutex
	state        map[outbox.Scope]nativeTagScopeState
	backfill     *taggov.AttachmentBackfiller
	backfilled   map[outbox.Scope]attachmentBackfillState
}

// attachmentBackfillState bounds the one-shot takeover backfill of one scope.
type attachmentBackfillState struct {
	done     bool
	attempts int
}

// maxAttachmentBackfillAttempts stops a failing scan from retrying on every tick.
const maxAttachmentBackfillAttempts = 3

func newNativeTagRollout(cfg Config, db *store.DB, managed *taggov.ManagedStore, precondition *taggov.ManagedPreconditioner, report func(string)) *nativeTagRollout {
	r := &nativeTagRollout{db: db, managed: managed, precondition: precondition, report: report, state: make(map[outbox.Scope]nativeTagScopeState)}
	kbs := cfg.NativeTagKBIDs
	if kbs == nil {
		kbs = cfg.KnowledgeBaseIDs
	}
	if !cfg.NativeTagWritesPaused {
		for _, kb := range kbs {
			scope := outbox.Scope{TenantID: cfg.TenantID, KnowledgeBaseID: kb}
			r.scopes = append(r.scopes, scope)
			r.state[scope] = tagDirectoryPending
		}
	}
	return r
}

func (r *nativeTagRollout) readyScopes() []outbox.Scope {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ready []outbox.Scope
	for _, scope := range r.scopes {
		if r.state[scope] == tagDirectoryReady {
			ready = append(ready, scope)
		}
	}
	return ready
}

func (r *nativeTagRollout) set(scope outbox.Scope, state nativeTagScopeState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state[scope] = state
}

// withAttachmentBackfill enables the one-shot takeover backfill of confirmed
// attachment ownership. A nil backfiller leaves the rollout unchanged.
func (r *nativeTagRollout) withAttachmentBackfill(b *taggov.AttachmentBackfiller) *nativeTagRollout {
	if r == nil || b == nil {
		return r
	}
	r.backfill = b
	r.backfilled = make(map[outbox.Scope]attachmentBackfillState)
	return r
}

// backfillAttachments applies the built-in attachment tag to attachments whose
// native ownership is already confirmed. It runs at most once per scope, retries
// a failing scan a bounded number of times and never blocks the tag directory
// from becoming ready.
func (r *nativeTagRollout) backfillAttachments(ctx context.Context, scope outbox.Scope) {
	if r == nil || r.backfill == nil || ctx.Err() != nil {
		return
	}
	r.mu.Lock()
	state := r.backfilled[scope]
	if state.done || state.attempts >= maxAttachmentBackfillAttempts {
		r.mu.Unlock()
		return
	}
	state.attempts++
	r.backfilled[scope] = state
	r.mu.Unlock()
	if _, err := r.backfill.Run(ctx, scope.TenantID, scope.KnowledgeBaseID); err != nil {
		r.report("attachment_tag_backfill_blocked")
		return
	}
	r.mu.Lock()
	state.done = true
	r.backfilled[scope] = state
	r.mu.Unlock()
}

func (r *nativeTagRollout) initialize(ctx context.Context) {
	for _, scope := range r.scopes {
		r.mu.Lock()
		state := r.state[scope]
		r.mu.Unlock()
		if ctx.Err() != nil {
			continue
		}
		if state != tagDirectoryPending {
			if state == tagDirectoryReady {
				r.backfillAttachments(ctx, scope)
			}
			continue
		}
		// The SQLite snapshot also finds inactive native entries and orphaned
		// bindings that the live native catalog cannot return.
		if _, err := r.precondition.MissingLifecycleStateTags(ctx, scope.TenantID, scope.KnowledgeBaseID); err != nil {
			r.unavailable(ctx, scope, err)
			continue
		}
		document, err := r.managed.InitializeLifecycleDirectory(ctx, scope.TenantID, scope.KnowledgeBaseID)
		switch {
		case err != nil:
			r.unavailable(ctx, scope, err)
		case !document:
			r.set(scope, tagDirectoryStopped)
		default:
			// Pre-creating the built-in attachment tag is best effort: the
			// per-document write still fails closed and queues a retry task.
			if err := r.managed.EnsureAttachmentTag(ctx, scope.TenantID, scope.KnowledgeBaseID); err != nil {
				r.report("attachment_tag_directory_blocked")
			}
			if err := r.verify(ctx, scope); err != nil {
				r.unavailable(ctx, scope, err)
				continue
			}
			if err := taggov.RecoverMissingLifecycleDirectory(ctx, r.db, scope.TenantID, scope.KnowledgeBaseID, time.Now()); err != nil {
				r.unavailable(ctx, scope, err)
				continue
			}
			r.set(scope, tagDirectoryReady)
			r.backfillAttachments(ctx, scope)
		}
	}
}

func (r *nativeTagRollout) verify(ctx context.Context, scope outbox.Scope) error {
	missing, err := r.precondition.MissingLifecycleStateTags(ctx, scope.TenantID, scope.KnowledgeBaseID)
	if err == nil && len(missing) != 0 {
		return errors.New("native_tag_directory_incomplete")
	}
	return err
}

func (r *nativeTagRollout) unavailable(ctx context.Context, scope outbox.Scope, err error) {
	if ctx.Err() != nil {
		return
	}
	state := tagDirectoryPending
	if nativeTagWriteStopped(err) {
		state = tagDirectoryStopped
	}
	r.set(scope, state)
	r.report("native_tag_directory_blocked")
}

func nativeTagWriteStopped(err error) bool {
	var permanent interface{ Permanent() bool }
	var upstream *weknora.UpstreamError
	return (errors.As(err, &permanent) && permanent.Permanent()) ||
		(errors.As(err, &upstream) && (upstream.RouteNotFound || upstream.Status == http.StatusUnauthorized || upstream.Status == http.StatusForbidden))
}

func (r *nativeTagRollout) guard(handle func(context.Context, outbox.Item) error) func(context.Context, outbox.Item) error {
	return func(ctx context.Context, item outbox.Item) error {
		scope := outbox.Scope{TenantID: item.TenantID, KnowledgeBaseID: item.KnowledgeBaseID}
		if err := r.verify(ctx, scope); err != nil {
			r.unavailable(ctx, scope, err)
			return outbox.ErrProjectionDeferred
		}
		err := handle(ctx, item)
		if nativeTagWriteStopped(err) {
			r.unavailable(ctx, scope, err)
			return outbox.ErrProjectionDeferred
		}
		return err
	}
}
