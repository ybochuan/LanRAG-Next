package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type managedTagConflict struct{}

func (managedTagConflict) Error() string   { return "native_tag_directory_conflict" }
func (managedTagConflict) Permanent() bool { return true }

// ManagedStore enables category-specific native writes for an isolated, paired profile.
type ManagedStore struct {
	*HTTPStore
	db  *store.DB
	key string
}

// NewManagedStore shares the catalog reader and trusts only the local Core to
// create the directory entry. It never falls back to the legacy write route.
func NewManagedStore(base *HTTPStore, db *store.DB, key string) *ManagedStore {
	return &ManagedStore{HTTPStore: base, db: db, key: key}
}

func (s *ManagedStore) ReplaceTags(context.Context, Scope, []string) error {
	return errors.New("full replacement is unavailable in classified tag mode")
}

func managedTagID(scope Scope, name string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "agentrag/native-tag/v1:%d:%s:%s", scope.TenantID, scope.KnowledgeBaseID, name)).String()
}

// InitializeLifecycleDirectory checks all candidate codes before asking Core
// to create missing entries. FAQ catalogs keep their native defaults.
func (s *ManagedStore) InitializeLifecycleDirectory(ctx context.Context, tenant uint64, kb string) (document bool, err error) {
	scope := Scope{TenantID: tenant, KnowledgeBaseID: kb, DocumentID: kb}
	if !s.validScope(scope) {
		return false, managedTagConflict{}
	}
	var response struct {
		Data struct {
			ID     string `json:"id"`
			Tenant uint64 `json:"tenant_id"`
			Type   string `json:"type"`
		} `json:"data"`
	}
	if err := s.client.JSON(ctx, http.MethodGet, "/api/v1/knowledge-bases/"+url.PathEscape(kb), nil, nil, &response); err != nil {
		return false, err
	}
	if response.Data.ID != kb || response.Data.Tenant != tenant {
		return false, managedTagConflict{}
	}
	switch response.Data.Type {
	case "faq":
		return false, nil
	case "document":
	default:
		return false, managedTagConflict{}
	}
	names := managedLifecycleNames()
	byName := make(map[string]string, len(names))
	byID := make(map[string]string, len(names))
	for _, name := range names {
		id := managedTagID(scope, name)
		byName[name], byID[id] = id, name
	}
	tags, err := s.Catalog(ctx, scope)
	if err != nil {
		return false, err
	}
	for _, tag := range tags {
		name := normalizeCode(tag.Name)
		if id, needed := byName[name]; needed && (tag.ID != id || tag.Name != name) {
			return false, managedTagConflict{}
		}
		if expected, needed := byID[tag.ID]; needed && expected != tag.Name {
			return false, managedTagConflict{}
		}
	}
	if err := s.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT canonical_name,tag_id FROM ext_kb_tag_mapping WHERE tenant_id=? AND knowledge_base_id=?`, strconv.FormatUint(tenant, 10), kb)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name, id string
			if err := rows.Scan(&name, &id); err != nil {
				return err
			}
			if expected, needed := byName[normalizeCode(name)]; needed && (expected != id || !canonicalProjectionCode(name)) {
				return managedTagConflict{}
			}
			if expected, needed := byID[id]; needed && expected != name {
				return managedTagConflict{}
			}
		}
		return rows.Err()
	}); err != nil {
		return false, err
	}
	for _, name := range names {
		if _, err := s.resolveManagedTag(ctx, scope, name); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *ManagedStore) resolveManagedTag(ctx context.Context, scope Scope, name string) (Tag, error) {
	if !s.validScope(scope) || !canonicalProjectionCode(name) {
		return Tag{}, managedTagConflict{}
	}
	want := managedTagID(scope, name)
	tenant := strconv.FormatUint(scope.TenantID, 10)
	check := func(tx *sql.Tx) error {
		var conflicts int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ext_kb_tag_mapping
WHERE tenant_id=? AND knowledge_base_id=? AND ((canonical_name=? AND tag_id<>?) OR (tag_id=? AND canonical_name<>?))`, tenant, scope.KnowledgeBaseID, name, want, want, name).Scan(&conflicts); err != nil {
			return err
		}
		if conflicts != 0 {
			return managedTagConflict{}
		}
		return nil
	}
	if err := s.db.View(ctx, check); err != nil {
		return Tag{}, err
	}
	var ack struct {
		Data nativeTag `json:"data"`
	}
	path := "/api/v1/knowledge-bases/" + url.PathEscape(scope.KnowledgeBaseID) + "/tags/governance/ensure"
	err := s.client.NativeTagJSON(ctx, http.MethodPost, path, s.key, map[string]string{"name": name, "operation_id": want}, &ack)
	if err != nil {
		var upstream *weknora.UpstreamError
		if errors.As(err, &upstream) && upstream.Status == http.StatusConflict {
			return Tag{}, managedTagConflict{}
		}
		return Tag{}, err
	}
	if ack.Data.ID != want || ack.Data.Name != name || ack.Data.TenantID != scope.TenantID || ack.Data.KBID != scope.KnowledgeBaseID {
		return Tag{}, managedTagConflict{}
	}
	err = s.db.Write(ctx, func(tx *sql.Tx) error {
		if err := check(tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO ext_kb_tag_mapping(tenant_id,knowledge_base_id,canonical_name,tag_id,verified_at) VALUES(?,?,?,?,?)
ON CONFLICT(tenant_id,knowledge_base_id,canonical_name) DO UPDATE SET verified_at=excluded.verified_at`, tenant, scope.KnowledgeBaseID, name, want, time.Now().UTC().UnixMilli())
		return err
	})
	return Tag{ID: want, Name: name}, err
}

type managedTagEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *ManagedStore) applyManaged(ctx context.Context, scope Scope, namespace, opID, fact string, current, desired []Tag) error {
	if !s.validScope(scope) || opID == "" || fact == "" {
		return errors.New("managed tag scope and current fact are required")
	}
	var body struct {
		Category  string            `json:"category"`
		Directory []managedTagEntry `json:"directory"`
		Expected  []string          `json:"expected_ids"`
		Desired   []string          `json:"desired_ids"`
		Operation string            `json:"operation_id"`
		Fact      string            `json:"fact_version"`
	}
	body.Category = strings.TrimSuffix(strings.TrimPrefix(namespace, "gov:"), ":")
	body.Operation, body.Fact = opID, fact
	body.Directory, body.Expected, body.Desired = []managedTagEntry{}, []string{}, []string{}
	seen := make(map[string]bool)
	for _, tags := range [][]Tag{current, desired} {
		for _, tag := range tags {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag.Name)), namespace) &&
				(!strings.HasPrefix(tag.Name, namespace) || managedTagID(scope, tag.Name) != tag.ID) {
				return managedTagConflict{}
			}
			if strings.HasPrefix(tag.Name, namespace) && !seen[tag.ID] {
				body.Directory = append(body.Directory, managedTagEntry{tag.ID, tag.Name})
				seen[tag.ID] = true
			}
		}
	}
	for _, tag := range current {
		if seen[tag.ID] {
			body.Expected = append(body.Expected, tag.ID)
		}
	}
	for _, tag := range desired {
		body.Desired = append(body.Desired, tag.ID)
	}
	if err := s.verifyAssociationBindings(ctx, scope, namespace, current, body.Directory); err != nil {
		return err
	}
	if sameIDs(body.Expected, body.Desired) {
		return nil
	}
	var ack struct {
		Data struct {
			IDs []string `json:"tag_ids"`
		} `json:"data"`
	}
	path := "/api/v1/knowledge-bases/" + url.PathEscape(scope.KnowledgeBaseID) + "/tags/governance/documents/" + url.PathEscape(scope.DocumentID)
	if err := s.client.NativeTagJSON(ctx, http.MethodPut, path, s.key, body, &ack); err != nil {
		return err
	}
	if ack.Data.IDs == nil || !sameIDs(ack.Data.IDs, body.Desired) {
		return errors.New("native classified tag write acknowledgement mismatch")
	}
	verified, err := s.ReadTags(ctx, scope)
	if err != nil {
		return err
	}
	actual := make([]string, 0, len(body.Desired))
	for _, tag := range verified {
		if strings.HasPrefix(tag.Name, namespace) {
			actual = append(actual, tag.ID)
		}
	}
	if !sameIDs(actual, body.Desired) {
		return errors.New("native classified tag verification mismatch")
	}
	return nil
}

// verifyAssociationBindings keeps ambiguous historical mappings out of the
// classified write even if the native tag has since lost its reserved name.
func (s *ManagedStore) verifyAssociationBindings(ctx context.Context, scope Scope, namespace string, current []Tag, directory []managedTagEntry) error {
	ids := make([]string, 0, len(current)+len(directory))
	want := make(map[string]string, len(directory))
	for _, entry := range directory {
		ids = append(ids, entry.ID)
		want[entry.ID] = entry.Name
	}
	for _, tag := range current {
		ids = append(ids, tag.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return s.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT tag_id,canonical_name,verified_at>0 FROM ext_kb_tag_mapping
WHERE tenant_id=? AND knowledge_base_id=? AND tag_id IN (SELECT value FROM json_each(?))`,
			strconv.FormatUint(scope.TenantID, 10), scope.KnowledgeBaseID, string(encoded))
		if err != nil {
			return err
		}
		defer rows.Close()
		matched := make(map[string]bool, len(want))
		for rows.Next() {
			var id, code string
			var verified bool
			if err := rows.Scan(&id, &code, &verified); err != nil {
				return err
			}
			expected, isManaged := want[id]
			if isManaged {
				if code != expected || !verified || matched[id] {
					return managedTagConflict{}
				}
				matched[id] = true
			} else if strings.HasPrefix(normalizeCode(code), namespace) {
				return managedTagConflict{}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(matched) != len(want) {
			return managedTagConflict{}
		}
		return nil
	})
}
