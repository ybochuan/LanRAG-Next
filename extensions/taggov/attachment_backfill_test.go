package taggov

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type fakeOwnershipLister struct {
	rows []weknora.AttachmentOwnership
	err  error
}

func (f *fakeOwnershipLister) ListAttachmentOwnership(ctx context.Context, kb string) ([]weknora.AttachmentOwnership, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

type recordingAttachmentTagger struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]error
}

func (r *recordingAttachmentTagger) TagAttachment(ctx context.Context, tenant uint64, kb, document, operation string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, document+"|"+kb+"|"+operation)
	return r.fail[document]
}

func (r *recordingAttachmentTagger) documents() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.calls))
	copy(out, r.calls)
	return out
}

func backfillOwnershipRows() []weknora.AttachmentOwnership {
	return []weknora.AttachmentOwnership{
		{ID: "doc-a", TenantID: 7, KnowledgeBaseID: "kb-a"},
		{ID: "att-1", TenantID: 7, KnowledgeBaseID: "kb-a", IsAttachment: true, ParentDocumentID: "doc-a"},
		{ID: "att-2", TenantID: 7, KnowledgeBaseID: "kb-a", IsAttachment: true, ParentDocumentID: "doc-missing"},
		{ID: "att-3", TenantID: 7, KnowledgeBaseID: "kb-a", IsAttachment: true, ParentDocumentID: "not-an-id", Reason: "invalid_attachment_parent"},
		{ID: "att-4", TenantID: 7, KnowledgeBaseID: "kb-a", IsAttachment: true, ParentDocumentID: "att-4"},
		{ID: "doc-b", TenantID: 7, KnowledgeBaseID: "kb-a"},
	}
}

func hasReport(reports []string, code string) bool {
	for _, got := range reports {
		if got == code {
			return true
		}
	}
	return false
}

func TestAttachmentBackfillTagsOnlyConfirmedOwnership(t *testing.T) {
	db := tagDatabase(t)
	tagger := &recordingAttachmentTagger{}
	reports := []string{}
	backfill := NewAttachmentBackfiller(tagger, db, &fakeOwnershipLister{rows: backfillOwnershipRows()}, func(code string) { reports = append(reports, code) })
	if backfill == nil {
		t.Fatal("the backfill must be available")
	}
	result, err := backfill.Run(t.Context(), 7, "kb-a")
	if err != nil {
		t.Fatal(err)
	}
	if result.Confirmed != 1 || result.Applied != 1 || result.Failed != 0 || result.Unconfirmed != 3 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if calls := tagger.documents(); len(calls) != 1 || calls[0] != "att-1|kb-a|attachment-takeover:att-1" {
		t.Fatalf("unconfirmed ownership reached the governed writer: %v", calls)
	}
	if !hasReport(reports, "attachment_tag_backfill_applied") || !hasReport(reports, "attachment_tag_backfill_unconfirmed") {
		t.Fatalf("missing reports: %v", reports)
	}
	queued, err := db.AttachmentTagTask(t.Context(), 7, "kb-a", "att-1")
	if err != nil {
		t.Fatal(err)
	}
	if queued.Status != "" {
		t.Fatalf("an applied attachment must not be queued: %+v", queued)
	}
}

func TestAttachmentBackfillQueuesFailedConfirmedAttachment(t *testing.T) {
	db := tagDatabase(t)
	tagger := &recordingAttachmentTagger{fail: map[string]error{"att-1": errors.New("write refused")}}
	reports := []string{}
	backfill := NewAttachmentBackfiller(tagger, db, &fakeOwnershipLister{rows: backfillOwnershipRows()}, func(code string) { reports = append(reports, code) })
	result, err := backfill.Run(t.Context(), 7, "kb-a")
	if err != nil {
		t.Fatal(err)
	}
	if result.Confirmed != 1 || result.Applied != 0 || result.Failed != 1 || result.Unconfirmed != 3 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if !hasReport(reports, "attachment_tag_backfill_partial") {
		t.Fatalf("a failed write must be reported: %v", reports)
	}
	task, err := db.AttachmentTagTask(t.Context(), 7, "kb-a", "att-1")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != store.AttachmentTagTaskPending || task.ParentDocumentID != "doc-a" || task.Error != "write refused" {
		t.Fatalf("the failed attachment was not queued for retry: %+v", task)
	}
	for _, id := range []string{"att-2", "att-3", "att-4"} {
		queued, err := db.AttachmentTagTask(t.Context(), 7, "kb-a", id)
		if err != nil {
			t.Fatal(err)
		}
		if queued.Status != "" {
			t.Fatalf("unconfirmed attachment %s must never be queued: %+v", id, queued)
		}
	}
}

func TestAttachmentBackfillClosesQueuedTaskAfterSuccess(t *testing.T) {
	db := tagDatabase(t)
	// A takeover after a failed pre-takeover import already queued the task.
	if err := db.RecordAttachmentTagTasks(t.Context(), []store.AttachmentTagTask{{
		TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "att-1", ParentDocumentID: "doc-a",
		Status: store.AttachmentTagTaskPending, Error: "native tag set is unverified",
	}}); err != nil {
		t.Fatal(err)
	}
	tagger := &recordingAttachmentTagger{}
	backfill := NewAttachmentBackfiller(tagger, db, &fakeOwnershipLister{rows: backfillOwnershipRows()}, nil)
	result, err := backfill.Run(t.Context(), 7, "kb-a")
	if err != nil {
		t.Fatal(err)
	}
	if result.Applied != 1 || result.Failed != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	task, err := db.AttachmentTagTask(t.Context(), 7, "kb-a", "att-1")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != store.AttachmentTagTaskApplied || task.Error != "" {
		t.Fatalf("a satisfied task must be closed: %+v", task)
	}
}

func TestAttachmentBackfillRejectsInvalidScopeAndMissingDependencies(t *testing.T) {
	db := tagDatabase(t)
	tagger := &recordingAttachmentTagger{}
	if NewAttachmentBackfiller(nil, db, &fakeOwnershipLister{}, nil) != nil {
		t.Fatal("a missing tagger must disable the backfill")
	}
	if NewAttachmentBackfiller(tagger, nil, &fakeOwnershipLister{}, nil) != nil {
		t.Fatal("a missing database must disable the backfill")
	}
	if NewAttachmentBackfiller(tagger, db, nil, nil) != nil {
		t.Fatal("a missing lister must disable the backfill")
	}
	backfill := NewAttachmentBackfiller(tagger, db, &fakeOwnershipLister{err: errors.New("upstream unavailable")}, nil)
	if _, err := backfill.Run(t.Context(), 7, "kb-a"); err == nil {
		t.Fatal("a failed ownership scan must surface")
	}
	if _, err := backfill.Run(t.Context(), 0, "kb-a"); err == nil {
		t.Fatal("an empty tenant must be rejected")
	}
	if _, err := backfill.Run(t.Context(), 7, ""); err == nil {
		t.Fatal("an empty knowledge base must be rejected")
	}
	if calls := tagger.documents(); len(calls) != 0 {
		t.Fatalf("no tag write may happen: %v", calls)
	}
}
