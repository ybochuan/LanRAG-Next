package taggov

import (
	"context"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// AttachmentOwnershipLister reads native ownership evidence without writing.
type AttachmentOwnershipLister interface {
	ListAttachmentOwnership(ctx context.Context, kb string) ([]weknora.AttachmentOwnership, error)
}

// AttachmentTagger applies the built-in attachment tag to one document. The
// governed managed store satisfies it; the seam keeps the backfill testable
// without a second copy of the native HTTP fixture.
type AttachmentTagger interface {
	TagAttachment(ctx context.Context, tenant uint64, kb, document, operation string) error
}

// AttachmentBackfillResult counts one takeover backfill. Unconfirmed rows are
// reported only: they are never written and never queued.
type AttachmentBackfillResult struct {
	Confirmed   int
	Applied     int
	Failed      int
	Unconfirmed int
}

// closeQueuedTask marks a task queued before the takeover as applied now that the
// governed write succeeded. No pending row is the normal case and is not an error.
func (b *AttachmentBackfiller) closeQueuedTask(ctx context.Context, tenant uint64, kb, document string) error {
	err := b.db.ResolveAttachmentTagTask(ctx, tenant, kb, document, store.AttachmentTagTaskApplied, "")
	if err == nil || errors.Is(err, store.ErrAttachmentConflict) {
		return nil
	}
	return err
}

// attachmentTakeoverOperationPrefix keeps one idempotent operation per document.
const attachmentTakeoverOperationPrefix = "attachment-takeover:"

// AttachmentBackfiller applies the built-in attachment tag to attachments whose
// native ownership is already confirmed. It never guesses a parent, never
// touches documents that are not attachments and never rewrites other tags.
type AttachmentBackfiller struct {
	tagger AttachmentTagger
	db     *store.DB
	lister AttachmentOwnershipLister
	report func(string)
}

// NewAttachmentBackfiller returns nil when any dependency is missing, so the
// caller can skip the backfill instead of failing a takeover.
func NewAttachmentBackfiller(tagger AttachmentTagger, db *store.DB, lister AttachmentOwnershipLister, report func(string)) *AttachmentBackfiller {
	if tagger == nil || db == nil || lister == nil {
		return nil
	}
	if report == nil {
		report = func(string) {}
	}
	return &AttachmentBackfiller{tagger: tagger, db: db, lister: lister, report: report}
}

// Run tags every attachment of one library whose parent document is present in
// the same library. A confirmed attachment whose tag write fails is queued as a
// pending task so the workbench retry stays available; a queued task that this
// run satisfies is closed, and an unconfirmed row is only counted. The scan
// itself is read-only apart from the governed tag writes.
func (b *AttachmentBackfiller) Run(ctx context.Context, tenant uint64, kb string) (AttachmentBackfillResult, error) {
	var result AttachmentBackfillResult
	if b == nil || b.tagger == nil || b.db == nil || b.lister == nil {
		return result, errors.New("attachment backfill unavailable")
	}
	if tenant == 0 || !weknora.ValidID(kb) {
		return result, errors.New("invalid attachment backfill scope")
	}
	rows, err := b.lister.ListAttachmentOwnership(ctx, kb)
	if err != nil {
		return result, err
	}
	present := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.Reason == "" {
			present[row.ID] = true
		}
	}
	tasks := []store.AttachmentTagTask{}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !row.IsAttachment {
			continue
		}
		if row.Reason != "" || row.ParentDocumentID == row.ID || !present[row.ParentDocumentID] {
			result.Unconfirmed++
			continue
		}
		result.Confirmed++
		if err := b.tagger.TagAttachment(ctx, tenant, kb, row.ID, attachmentTakeoverOperationPrefix+row.ID); err != nil {
			result.Failed++
			tasks = append(tasks, store.AttachmentTagTask{
				TenantID: tenant, KnowledgeBaseID: kb, DocumentID: row.ID,
				ParentDocumentID: row.ParentDocumentID, Status: store.AttachmentTagTaskPending, Error: err.Error(),
			})
			continue
		}
		result.Applied++
		if err := b.closeQueuedTask(ctx, tenant, kb, row.ID); err != nil {
			return result, errors.New("attachment tag task not closed")
		}
	}
	if len(tasks) != 0 {
		if err := b.db.RecordAttachmentTagTasks(ctx, tasks); err != nil {
			return result, errors.New("attachment tag tasks not recorded")
		}
	}
	if result.Unconfirmed != 0 {
		b.report("attachment_tag_backfill_unconfirmed")
	}
	switch {
	case result.Failed != 0:
		b.report("attachment_tag_backfill_partial")
	case result.Applied != 0:
		b.report("attachment_tag_backfill_applied")
	}
	return result, nil
}
