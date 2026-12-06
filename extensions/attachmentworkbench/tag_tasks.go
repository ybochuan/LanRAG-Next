package attachmentworkbench

import (
	"context"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// ResolveTagTask applies or dismisses one pending attachment tag task. A retry
// writes the built-in governed attachment tag through the classified family
// route, which preserves every other tag on the document; an ignore only
// dismisses the queue entry. Neither action writes a business receipt: the
// pending row is the guard and both actions are idempotent.
func (s *Service) ResolveTagTask(ctx context.Context, scope Scope, action, actor, operation string, c Command) error {
	if s == nil || s.client == nil || s.db == nil || s.client.TenantID() != scope.Tenant {
		return business.ErrUnavailable
	}
	if actor == "" || !weknora.ValidID(operation) || len(operation) > 128 ||
		!weknora.ValidID(c.Parent) || !weknora.ValidID(c.Document) || c.Parent == c.Document {
		return business.ErrInvalid
	}
	if action != "tag_retry" && action != "tag_ignore" {
		return business.ErrInvalid
	}
	task, err := s.db.AttachmentTagTask(ctx, scope.Tenant, scope.KB, c.Document)
	if err != nil {
		return err
	}
	if task.Status != store.AttachmentTagTaskPending || task.ParentDocumentID != c.Parent {
		return store.ErrAttachmentConflict
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if action == "tag_ignore" {
		return s.db.ResolveAttachmentTagTask(ctx, scope.Tenant, scope.KB, c.Document, store.AttachmentTagTaskIgnored, "")
	}
	docs, err := s.documents(ctx, scope, c.Parent, c.Document)
	if err != nil {
		return err
	}
	parent, child := docs[c.Parent], docs[c.Document]
	if parent.ID == "" || child.ID == "" || parent.IsAttachment || !child.IsAttachment ||
		child.ParentDocumentID != parent.ID || parent.ParseStatus == "deleting" || child.ParseStatus == "deleting" {
		return store.ErrAttachmentConflict
	}
	if s.tagger == nil {
		return business.ErrUnavailable
	}
	if err := s.tagger.TagAttachment(ctx, scope.Tenant, scope.KB, c.Document, "attachment-tag-retry:"+operation); err != nil {
		if recordErr := s.db.SetAttachmentTagTaskError(ctx, scope.Tenant, scope.KB, c.Document, err.Error()); recordErr != nil {
			return errors.Join(err, recordErr)
		}
		return err
	}
	return s.db.ResolveAttachmentTagTask(ctx, scope.Tenant, scope.KB, c.Document, store.AttachmentTagTaskApplied, "")
}
