// Package related verifies both ends of the current document relationships.
package related

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// ErrConflict means the source moved or the candidate set exceeds the safe limit.
var ErrConflict = errors.New("related document source changed or candidate limit exceeded")

type documentKey struct{ kb, document string }

// Query refreshes targets outside the DB transaction. It then reads the edges
// again and checks both ends in the same snapshot before exposing a relation.
// verifyTarget reports ineligible targets as false.
func Query(ctx context.Context, db *store.DB, scope provenance.Scope, doc, version string, readableKBs []string,
	verifyTarget func(context.Context, provenance.Scope, string) (string, bool, error),
	checkCurrent func(context.Context, *sql.Tx, provenance.Scope, string, string) (bool, error),
) ([]store.RelatedDocument, error) {
	load := func(tx *sql.Tx) ([]store.RelatedDocumentPin, error) {
		current, err := checkCurrent(ctx, tx, scope, doc, version)
		if err != nil {
			return nil, err
		}
		if !current {
			return nil, ErrConflict
		}
		pins, err := store.ReadRelatedDocumentPinsTx(ctx, tx, scope.TenantID, scope.KnowledgeBaseID, doc, version, readableKBs)
		if len(pins) > 100 {
			return nil, ErrConflict
		}
		return pins, err
	}
	var pins []store.RelatedDocumentPin
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var err error
		pins, err = load(tx)
		return err
	}); err != nil {
		return nil, err
	}
	verified := make(map[documentKey]string)
	for _, pin := range pins {
		target := provenance.Scope{TenantID: scope.TenantID, KnowledgeBaseID: pin.KnowledgeBaseID}
		version, eligible, err := verifyTarget(ctx, target, pin.DocumentID)
		if err != nil {
			return nil, err
		}
		if !eligible || (version != pin.VersionID && pin.EdgeType != "template_for") {
			continue
		}
		verified[documentKey{pin.KnowledgeBaseID, pin.DocumentID}] = version
	}
	out := []store.RelatedDocument{}
	err := db.View(ctx, func(tx *sql.Tx) error {
		currentPins, err := load(tx)
		if err != nil {
			return err
		}
		for _, pin := range currentPins {
			version := verified[documentKey{pin.KnowledgeBaseID, pin.DocumentID}]
			if version == "" {
				continue
			}
			if version != pin.VersionID {
				if pin.EdgeType != "template_for" {
					continue
				}
				presentationOnly, err := store.IsAttachmentPresentationRevisionTx(ctx, tx, pin.VersionID, version)
				if err != nil {
					return err
				}
				if !presentationOnly {
					continue
				}
			}
			target := provenance.Scope{TenantID: scope.TenantID, KnowledgeBaseID: pin.KnowledgeBaseID}
			current, err := checkCurrent(ctx, tx, target, pin.DocumentID, version)
			if err != nil {
				return err
			}
			if current {
				out = append(out, pin.RelatedDocument)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
