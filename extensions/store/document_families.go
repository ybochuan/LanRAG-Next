package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
)

// DocumentFamily is the confirmed business family displayed for a document.
type DocumentFamily struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// DocumentFamilies resolves memberships for a batch of scoped document IDs.
func (db *DB) DocumentFamilies(ctx context.Context, tenant uint64, kb string, ids []string) (map[string]DocumentFamily, error) {
	families := make(map[string]DocumentFamily)
	if len(ids) == 0 {
		return families, nil
	}
	body, _ := json.Marshal(ids)
	err := db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT m.document_id,m.business_family_id,f.label
FROM ext_business_document_family_members m
JOIN ext_business_document_families f USING(tenant_id,knowledge_base_id,business_family_id)
WHERE m.tenant_id=? AND m.knowledge_base_id=? AND m.document_id IN (SELECT value FROM json_each(?))`,
			strconv.FormatUint(tenant, 10), kb, string(body))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var family DocumentFamily
			if err := rows.Scan(&id, &family.ID, &family.Label); err != nil {
				return err
			}
			families[id] = family
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return families, nil
}
