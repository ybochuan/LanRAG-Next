package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// RetrievalScope narrows a Core-authorized SQLite document set. M2 still
// determines whether the selected documents are readable.
type RetrievalScope struct {
	DB         *store.DB
	NativePath string
}

// ExcludedDocumentIDs returns the complement of the tag union in one KB.
// A missing or ambiguous mapping invalidates the selection.
func (p RetrievalScope) ExcludedDocumentIDs(ctx context.Context, r contract.BeforeRetrieveRequest) ([]string, error) {
	if p.DB == nil || r.Validate() != nil || len(r.KnowledgeBaseIDs) != 1 || len(r.KnowledgeIDs) == 0 {
		return nil, errors.New("tag resolution requires one KB and explicit authorized documents")
	}
	kb := r.KnowledgeBaseIDs[0]
	if len(r.TagScopes[kb]) == 0 {
		return nil, errors.New("tag resolution requires an explicit tag selection")
	}
	schema := p.DB.NativeSchema()
	tenant := strconv.FormatUint(r.TenantID, 10)
	var excluded []string
	err := p.DB.ViewNative(ctx, p.NativePath, func(tx *sql.Tx) error {
		tags, err := resolveTagInputs(ctx, tx, schema, tenant, kb, r.TagScopes[kb])
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT k.id FROM `+schema+`.knowledges k
			WHERE k.tenant_id=? AND k.knowledge_base_id=? AND k.deleted_at IS NULL
			AND k.enable_status='enabled' AND k.parse_status='completed'
			AND k.id IN (SELECT value FROM json_each(?))
			AND (EXISTS (SELECT 1 FROM `+schema+`.knowledge_tag_relations r
				WHERE r.knowledge_id=k.id AND r.tag_id IN (SELECT value FROM json_each(?)))
			OR EXISTS (SELECT 1 FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+`
				WHERE c.tenant_id=? AND c.knowledge_base_id=k.knowledge_base_id AND c.document_id=k.id
				AND c.state IN (SELECT value FROM json_each(?)) AND `+store.LifecycleCurrentVerifiedSQL+`)
			OR EXISTS (SELECT 1 FROM ext_business_document_family_members f
				WHERE f.tenant_id=? AND f.knowledge_base_id=k.knowledge_base_id AND f.document_id=k.id
				AND f.business_family_id IN (SELECT value FROM json_each(?)))
			OR EXISTS (SELECT 1 FROM ext_document_relations r WHERE r.tenant_id=? AND r.status='active'
				AND r.edge_type IN (SELECT value FROM json_each(?)) AND
				((r.knowledge_base_id=k.knowledge_base_id AND r.document_id=k.id)
				OR (r.target_knowledge_base_id=k.knowledge_base_id AND r.target_document_id=k.id))))`,
			tenant, kb, tagScopeJSON(r.KnowledgeIDs), tagScopeJSON(tags.manual), tenant, tagScopeJSON(tags.states),
			tenant, tagScopeJSON(tags.families), tenant, tagScopeJSON(tags.relations))
		if err != nil {
			return err
		}
		defer rows.Close()
		matched := make(map[string]bool)
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			matched[id] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range r.KnowledgeIDs {
			if !matched[id] {
				excluded = append(excluded, id)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return excluded, nil
}

type retrievalTags struct {
	manual, states, families, relations []string
}

func resolveTagInputs(ctx context.Context, tx *sql.Tx, schema, tenant, kb string, ids []string) (retrievalTags, error) {
	var tags retrievalTags
	rows, err := tx.QueryContext(ctx, `SELECT requested.value,t.id,t.name,
		COALESCE(t.tenant_id=? AND t.knowledge_base_id=?,0),t.deleted_at IS NULL,
		COUNT(m.canonical_name),MAX(CASE WHEN m.verified_at>0 THEN m.canonical_name END)
		FROM json_each(?) requested
		LEFT JOIN `+schema+`.knowledge_tags t ON t.id=requested.value
		LEFT JOIN ext_kb_tag_mapping m ON m.tag_id=requested.value AND m.tenant_id=? AND m.knowledge_base_id=?
		GROUP BY requested.value,t.id,t.name,t.tenant_id,t.knowledge_base_id,t.deleted_at`,
		tenant, kb, tagScopeJSON(ids), tenant, kb)
	if err != nil {
		return tags, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var nativeID, nativeName, canonical sql.NullString
		var inScope, live bool
		var mappings int
		if err := rows.Scan(&id, &nativeID, &nativeName, &inScope, &live, &mappings, &canonical); err != nil {
			return tags, err
		}
		if nativeID.Valid && !inScope {
			return tags, contract.ErrTagScopeIncompatible
		}
		if mappings == 0 && nativeID.Valid && live && nativeName.String != "" && !strings.HasPrefix(nativeName.String, "gov:") {
			tags.manual = append(tags.manual, id)
			continue
		}
		if mappings != 1 || !canonical.Valid || (nativeID.Valid && nativeName.String != canonical.String) {
			return tags, contract.ErrTagScopeIncompatible
		}
		_, value, _ := strings.Cut(strings.TrimPrefix(canonical.String, "gov:"), ":")
		switch {
		case strings.HasPrefix(canonical.String, "gov:state:") && supportedScopeState(value):
			tags.states = append(tags.states, value)
		case strings.HasPrefix(canonical.String, familyNamespace) && value != "":
			tags.families = append(tags.families, value)
		case strings.HasPrefix(canonical.String, relationNamespace) && value != "":
			tags.relations = append(tags.relations, value)
		default:
			return tags, contract.ErrTagScopeIncompatible
		}
	}
	return tags, rows.Err()
}

func tagScopeJSON(ids []string) string {
	if len(ids) == 0 {
		return "[]"
	}
	encoded, _ := json.Marshal(ids)
	return string(encoded)
}

func supportedScopeState(state string) bool {
	switch state {
	case "pending", "scheduled", "active", "stale", "archived", "superseded", "failed":
		return true
	default:
		return false
	}
}
