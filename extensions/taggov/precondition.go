package taggov

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// Preconditioner checks whether a native KB already exposes the canonical
// lifecycle tags that governed projections need. It never creates a tag.
type Preconditioner struct{ catalog Catalog }

// NewPreconditioner shares the native catalog reader.
func NewPreconditioner(catalog Catalog) *Preconditioner {
	return &Preconditioner{catalog: catalog}
}

// ManagedPreconditioner verifies both directory domains in a read-only SQLite view.
type ManagedPreconditioner struct {
	db         *store.DB
	nativePath string
}

// NewManagedPreconditioner checks the directory required by classified writes.
func NewManagedPreconditioner(db *store.DB, nativePath string) *ManagedPreconditioner {
	return &ManagedPreconditioner{db: db, nativePath: nativePath}
}

// MissingLifecycleStateTags reports missing entries or an integrity error.
func (p *ManagedPreconditioner) MissingLifecycleStateTags(ctx context.Context, tenant uint64, kb string) ([]string, error) {
	if p == nil || p.db == nil || tenant == 0 || !weknora.ValidID(kb) {
		return nil, errors.New("invalid managed tag preconditioner configuration or scope")
	}
	scope := Scope{TenantID: tenant, KnowledgeBaseID: kb}
	missing := []string{}
	err := p.db.ViewNative(ctx, p.nativePath, func(tx *sql.Tx) error {
		schema := p.db.NativeSchema()
		var kbType string
		if err := tx.QueryRowContext(ctx, `SELECT type FROM `+schema+`.knowledge_bases WHERE tenant_id=? AND id=? AND deleted_at IS NULL`, tenant, kb).Scan(&kbType); err != nil {
			return err
		}
		if kbType == "faq" {
			return nil
		}
		if kbType != "document" {
			return managedTagConflict{}
		}
		directory, err := readProjectionDirectory(ctx, tx, tx, schema, scope)
		if err != nil {
			return err
		}
		for _, code := range managedLifecycleNames() {
			switch directory.check(code).Reason {
			case "":
			case "directory_missing", "binding_missing":
				missing = append(missing, code)
			default:
				return managedTagConflict{}
			}
		}
		return nil
	})
	return missing, err
}

// LifecycleStateTagNames returns the canonical state tags in stable order.
func LifecycleStateTagNames() []string {
	return []string{
		"gov:state:" + string(lifecycle.Pending),
		"gov:state:" + string(lifecycle.Scheduled),
		"gov:state:" + string(lifecycle.Active),
		"gov:state:" + string(lifecycle.Stale),
	}
}

func managedLifecycleNames() []string {
	return append(LifecycleStateTagNames(), "gov:state:archived", "gov:state:superseded", "gov:state:failed")
}

// MissingLifecycleStateTags reads the full KB-local catalog once and returns
// canonical state tags that are absent. A read failure is returned as-is; the
// caller must not report a clean precondition on an unreadable catalog.
func (p *Preconditioner) MissingLifecycleStateTags(ctx context.Context, tenantID uint64, kbID string) ([]string, error) {
	if p == nil || p.catalog == nil || tenantID == 0 || !weknora.ValidID(kbID) {
		return nil, errors.New("invalid tag preconditioner configuration or scope")
	}
	// Catalog uses only tenant and KB; the document slot is filled with the KB
	// ID solely to satisfy the shared scope shape.
	tags, err := p.catalog.Catalog(ctx, Scope{TenantID: tenantID, KnowledgeBaseID: kbID, DocumentID: kbID})
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(tags))
	for _, tag := range tags {
		present[strings.TrimSpace(tag.Name)] = true
	}
	names := LifecycleStateTagNames()
	missing := make([]string, 0, len(names))
	for _, name := range names {
		if !present[name] {
			missing = append(missing, name)
		}
	}
	return missing, nil
}
