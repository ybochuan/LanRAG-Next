package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// LegacyTagShadow compares a stored tag reference with current lifecycle facts
// inside a caller-supplied authorization boundary.
type LegacyTagShadow struct {
	Decision   string `json:"decision"`
	Compared   int    `json:"compared"`
	LegacyOnly int    `json:"legacy_only"`
	FactOnly   int    `json:"fact_only"`
	Unverified int    `json:"unverified"`
}

// CompareLegacyStateTag only reads snapshots. authorizedDocuments must be an
// explicit result of native authorization. An equal result is diagnostic and
// cannot grant access or substitute for live retrieval policy.
func CompareLegacyStateTag(ctx context.Context, native, extension *sql.Tx, tenant uint64, kb, tagID string, authorizedDocuments []string) (LegacyTagShadow, error) {
	result := LegacyTagShadow{Decision: "incompatible"}
	if tenant == 0 || kb == "" || tagID == "" || len(authorizedDocuments) == 0 {
		return result, errors.New("tenant, knowledge base, tag and explicit authorized documents required")
	}
	if len(authorizedDocuments) > 1000 {
		return result, errors.New("split the authorized documents into batches of at most 1000")
	}
	var name string
	err := native.QueryRowContext(ctx, "SELECT name FROM knowledge_tags WHERE id=? AND tenant_id=? AND knowledge_base_id=? AND deleted_at IS NULL", tagID, tenant, kb).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if !strings.HasPrefix(name, "gov:") {
		result.Decision = "retain_native"
		return result, nil
	}
	state, isState := strings.CutPrefix(name, "gov:state:")
	if !isState {
		return result, nil
	}
	switch state {
	case "pending", "scheduled", "active", "stale", "archived", "superseded", "failed":
	default:
		return result, nil
	}
	var count, byName int
	if err := extension.QueryRowContext(ctx, `SELECT count(*),count(CASE WHEN canonical_name=? AND verified_at>0 THEN 1 END)
FROM ext_kb_tag_mapping WHERE tenant_id=? AND knowledge_base_id=? AND tag_id=?`,
		name, strconv.FormatUint(tenant, 10), kb, tagID).Scan(&count, &byName); err != nil {
		return result, err
	}
	if count != 1 || byName != 1 {
		return result, nil
	}
	scope, err := json.Marshal(authorizedDocuments)
	if err != nil {
		return result, err
	}
	rows, err := native.QueryContext(ctx, `SELECT k.id, EXISTS(SELECT 1 FROM knowledge_tag_relations r WHERE r.knowledge_id=k.id AND r.tag_id=?)
FROM knowledges k WHERE k.tenant_id=? AND k.knowledge_base_id=? AND k.deleted_at IS NULL
AND k.id IN (SELECT value FROM json_each(?))`, tagID, tenant, kb, string(scope))
	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var doc string
		var legacy bool
		if err := rows.Scan(&doc, &legacy); err != nil {
			return result, err
		}
		result.Compared++
		current, _, err := store.ReadLifecycleCurrentTx(ctx, extension, tenant, kb, doc)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrLifecycleInconsistent) {
			result.Unverified++
			continue
		}
		if err != nil {
			return result, err
		}
		fact := current == state
		if legacy && !fact {
			result.LegacyOnly++
		}
		if fact && !legacy {
			result.FactOnly++
		}
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if result.Compared == 0 || result.Unverified != 0 {
		return result, nil
	}
	if result.LegacyOnly != 0 || result.FactOnly != 0 {
		result.Decision = "different"
	} else {
		result.Decision = "equal"
	}
	return result, nil
}
