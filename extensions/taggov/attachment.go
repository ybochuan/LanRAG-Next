package taggov

import (
	"context"
	"errors"
	"strings"
)

// AttachmentTagName is the built-in governed tag that marks a document as an
// attachment extracted from another document. It lives in the family category,
// so the classified write route can add it without touching ordinary or state
// tags.
const AttachmentTagName = familyNamespace + "attachment"

// maxAttachmentTagOperation bounds the operation identifier sent upstream.
const maxAttachmentTagOperation = 128

// EnsureAttachmentTag creates the built-in attachment tag of one document
// library so the catalog lists it before the first attachment is imported.
func (s *ManagedStore) EnsureAttachmentTag(ctx context.Context, tenant uint64, kb string) error {
	if s == nil || s.db == nil || s.HTTPStore == nil {
		return errors.New("managed tag store unavailable")
	}
	scope := Scope{TenantID: tenant, KnowledgeBaseID: kb, DocumentID: kb}
	if !s.validScope(scope) {
		return managedTagConflict{}
	}
	_, err := s.resolveManagedTag(ctx, scope, AttachmentTagName)
	return err
}

// TagAttachment adds the built-in attachment tag to one document through the
// classified family route. Every other family tag already on the document is
// preserved, and ordinary or state tags are never rewritten. The write fails
// closed when the current tag set cannot be verified.
func (s *ManagedStore) TagAttachment(ctx context.Context, tenant uint64, kb, document, operation string) error {
	if s == nil || s.db == nil || s.HTTPStore == nil {
		return errors.New("managed tag store unavailable")
	}
	scope := Scope{TenantID: tenant, KnowledgeBaseID: kb, DocumentID: document}
	if !s.validScope(scope) || operation == "" || len(operation) > maxAttachmentTagOperation {
		return errors.New("invalid attachment tag scope or operation")
	}
	tag, err := s.resolveManagedTag(ctx, scope, AttachmentTagName)
	if err != nil {
		return err
	}
	current, err := s.ReadTags(ctx, scope)
	if err != nil {
		return err
	}
	desired := make([]Tag, 0, len(current)+1)
	desired = append(desired, tag)
	for _, existing := range current {
		if strings.HasPrefix(existing.Name, familyNamespace) && existing.ID != tag.ID {
			desired = append(desired, existing)
		}
	}
	return s.applyManaged(ctx, scope, familyNamespace, operation, "attachment:"+document, current, desired)
}
