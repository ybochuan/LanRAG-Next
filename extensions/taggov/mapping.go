package taggov

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// Catalog reads a complete native KB-local catalog, not a cache of old IDs.
type Catalog interface {
	Catalog(context.Context, Scope) ([]Tag, error)
}

// TagPreconditionError reports missing canonical tags that a projection requires.
// It is permanent until an operator creates those tags in the native KB.
type TagPreconditionError struct{ Missing []string }

func (e *TagPreconditionError) Error() string {
	return "tag_precondition: canonical tags missing: " + strings.Join(e.Missing, ", ")
}

// Permanent lets the outbox distinguish a configuration precondition from a
// transient transport failure without importing this package.
func (e *TagPreconditionError) Permanent() bool { return true }

// IsTagPrecondition reports whether err is a missing-canonical-tag condition.
func IsTagPrecondition(err error) bool {
	var target *TagPreconditionError
	return errors.As(err, &target)
}

// Mapping persists verified canonical-name to native-ID bindings per tenant/KB.
type Mapping struct {
	db      *store.DB
	catalog Catalog
}

// NewMapping shares its dependencies. Only family projections may create a tag.
func NewMapping(db *store.DB, catalog Catalog) *Mapping { return &Mapping{db, catalog} }

// Resolve refreshes from the native catalog before every write. Canonical tags
// must already exist in that KB; an absent/ambiguous mapping is never guessed.
func (m *Mapping) Resolve(ctx context.Context, scope Scope, name string) (Tag, error) {
	return m.resolve(ctx, scope, name, false)
}

func (m *Mapping) resolve(ctx context.Context, scope Scope, name string, createFamily bool) (Tag, error) {
	if m.db == nil || m.catalog == nil || !validScope(scope) {
		return Tag{}, errors.New("invalid mapping configuration or scope")
	}
	governed := false
	for _, prefix := range []string{"gov:state:", "gov:domain:", "gov:family:", "gov:relation:", "gov:parse:"} {
		if strings.HasPrefix(name, prefix) && len(name) > len(prefix) {
			governed = true
		}
	}
	if !governed {
		return Tag{}, errors.New("canonical governance tag name required")
	}
	if catalog, ok := m.catalog.(interface {
		resolveManagedTag(context.Context, Scope, string) (Tag, error)
	}); ok {
		return catalog.resolveManagedTag(ctx, scope, name)
	}
	selected, err := m.catalogTag(ctx, scope, name)
	if err != nil {
		return Tag{}, err
	}
	if selected.ID == "" && createFamily && strings.HasPrefix(name, familyNamespace) {
		if catalog, ok := m.catalog.(interface {
			createFamilyTag(context.Context, Scope, string) error
		}); ok {
			createErr := catalog.createFamilyTag(ctx, scope, name)
			// A conflict or missing ACK can still mean the tag exists. Never
			// repeat POST here; use the KB-local catalog's verified native ID.
			selected, err = m.catalogTag(ctx, scope, name)
			if err != nil || selected.ID == "" && createErr != nil {
				return Tag{}, errors.Join(createErr, err)
			}
		}
	}
	if selected.ID == "" {
		return Tag{}, &TagPreconditionError{Missing: []string{name}}
	}
	err = m.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ext_kb_tag_mapping(tenant_id,knowledge_base_id,canonical_name,tag_id,verified_at) VALUES(?,?,?,?,?)
		ON CONFLICT(tenant_id,knowledge_base_id,canonical_name) DO UPDATE SET tag_id=excluded.tag_id,verified_at=excluded.verified_at`, strconv.FormatUint(scope.TenantID, 10), scope.KnowledgeBaseID, name, selected.ID, time.Now().UTC().UnixMilli())
		return err
	})
	if err != nil {
		return Tag{}, err
	}
	return selected, nil
}

func (m *Mapping) catalogTag(ctx context.Context, scope Scope, name string) (Tag, error) {
	tags, err := m.catalog.Catalog(ctx, scope)
	if err != nil {
		return Tag{}, err
	}
	var selected Tag
	for _, tag := range tags {
		if tag.Name == name {
			if selected.ID != "" {
				return Tag{}, errors.New("ambiguous canonical tag")
			}
			selected = tag
		}
	}
	return selected, nil
}
