package business

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

// RevisionAttachmentPins reads a single-file proposal's immutable endpoint pins,
// without observing or refreshing versions. Text and split workflows are not inferred.
func (s *Service) RevisionAttachmentPins(ctx context.Context, scope provenance.Scope, id string) (Publication, error) {
	if !validID(id) {
		return Publication{}, ErrInvalid
	}
	p, r, _, err := s.publication(ctx, scope, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Publication{}, ErrNotFound
	}
	if err != nil {
		return Publication{}, err
	}
	if !p.Binary || p.SplitID != "" || !validID(p.SourceDocumentID) || !validID(p.TargetDocumentID) ||
		p.SourceDocumentID == p.TargetDocumentID || !validID(p.SourceVersionID) || !validID(p.TargetVersionID) ||
		r.Status == "rejected" || r.Status == "stale" {
		return Publication{}, ErrConflict
	}
	return p, nil
}
