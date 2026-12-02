package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type inventoryReport struct {
	Mode           string          `json:"mode"`
	KBType         string          `json:"kb_type"`
	NativeVersion  int             `json:"native_schema"`
	ExtVersion     int             `json:"extension_schema"`
	Counts         map[string]int  `json:"counts"`
	Unique         map[string]bool `json:"unique_constraints"`
	StateDirectory map[string]int  `json:"state_directory"`
	Unavailable    []string        `json:"unavailable"`
}

func readInventory(ctx context.Context, nativePath, extensionPath string, tenant uint64, kb string) (inventoryReport, error) {
	report := inventoryReport{Mode: "shared", Counts: make(map[string]int), Unique: make(map[string]bool), StateDirectory: make(map[string]int), Unavailable: []string{}}
	if tenant == 0 || strings.TrimSpace(kb) == "" {
		return report, errors.New("inventory requires explicit tenant and knowledge base")
	}
	db, err := openSnapshot(nativePath)
	if err != nil {
		return report, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return report, err
	}
	defer conn.Close()
	ext := "main"
	if extensionPath != "" {
		uri, err := snapshotURI(extensionPath)
		if err != nil {
			return report, err
		}
		if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS extension", uri); err != nil {
			return report, err
		}
		ext, report.Mode = "extension", "separate"
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT type FROM main.knowledge_bases WHERE tenant_id=? AND id=? AND deleted_at IS NULL", tenant, kb).Scan(&report.KBType); err != nil {
		return report, fmt.Errorf("inventory knowledge base: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0) FROM main.schema_migrations").Scan(&report.NativeVersion); err != nil {
		return report, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0) FROM "+ext+".ext_schema_migrations").Scan(&report.ExtVersion); err != nil {
		return report, err
	}
	for _, constraint := range []struct{ label, schema, table, key string }{
		{"native_name_by_scope", "main", "knowledge_tags", "tenant_id,knowledge_base_id,name"},
		{"relation_pair", "main", "knowledge_tag_relations", "knowledge_id,tag_id"},
		{"mapping_name_by_scope", ext, "ext_kb_tag_mapping", "tenant_id,knowledge_base_id,canonical_name"},
		{"mapping_id_by_scope", ext, "ext_kb_tag_mapping", "tenant_id,knowledge_base_id,tag_id"},
	} {
		var unique bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pragma_index_list(?,?) il
WHERE il."unique"=1 AND il.partial=0 AND
(SELECT group_concat(name,',') FROM (SELECT COALESCE(name,'<expression>') AS name FROM pragma_index_info(il.name,?) ORDER BY seqno))=?)`,
			constraint.table, constraint.schema, constraint.schema, constraint.key).Scan(&unique); err != nil {
			return report, err
		}
		report.Unique[constraint.label] = unique
	}
	states := []string{"pending", "scheduled", "active", "stale", "archived", "superseded", "failed"}
	for _, state := range states {
		report.StateDirectory[state] = 0
	}
	tags, err := tx.QueryContext(ctx, `SELECT name,deleted_at IS NULL FROM main.knowledge_tags WHERE tenant_id=? AND knowledge_base_id=?`, tenant, kb)
	if err != nil {
		return report, err
	}
	normalized := make(map[string]int)
	for tags.Next() {
		var name string
		var live bool
		if err := tags.Scan(&name, &live); err != nil {
			tags.Close()
			return report, err
		}
		report.Counts["native_tags"]++
		if !live {
			report.Counts["soft_deleted_tags"]++
		}
		code := strings.ToLower(strings.TrimSpace(name))
		if !strings.HasPrefix(code, "gov:") {
			continue
		}
		report.Counts["reserved_names"]++
		normalized[code]++
		if name != code {
			report.Counts["noncanonical_names"]++
		}
		if state, isState := strings.CutPrefix(code, "gov:state:"); isState {
			if _, known := report.StateDirectory[state]; !known {
				report.Counts["legacy_state_codes"]++
			} else if live && code == name {
				report.StateDirectory[state]++
			}
		}
	}
	tags.Close()
	if err := tags.Err(); err != nil {
		return report, err
	}
	for _, count := range normalized {
		if count > 1 {
			report.Counts["duplicate_normalized_codes"]++
		}
	}
	for _, zero := range []string{"native_tags", "soft_deleted_tags", "reserved_names", "noncanonical_names", "legacy_state_codes", "duplicate_normalized_codes"} {
		report.Counts[zero] += 0
	}
	mapping := ext + ".ext_kb_tag_mapping"
	var mappings, mismatches, unverified, duplicateIDs int
	if err := tx.QueryRowContext(ctx, `WITH scoped AS (SELECT * FROM `+mapping+` WHERE tenant_id=? AND knowledge_base_id=?)
SELECT count(*),count(CASE WHEN t.id IS NULL OR t.deleted_at IS NOT NULL OR t.name<>m.canonical_name OR substr(t.name,1,4)<>'gov:' THEN 1 END),
count(CASE WHEN m.verified_at<=0 THEN 1 END),
(SELECT count(*) FROM (SELECT tag_id FROM scoped GROUP BY tag_id HAVING count(*)>1))
FROM scoped m LEFT JOIN main.knowledge_tags t ON t.id=m.tag_id AND CAST(t.tenant_id AS TEXT)=m.tenant_id AND t.knowledge_base_id=m.knowledge_base_id`,
		strconv.FormatUint(tenant, 10), kb).Scan(&mappings, &mismatches, &unverified, &duplicateIDs); err != nil {
		return report, err
	}
	report.Counts["mappings"], report.Counts["mapping_directory_mismatches"] = mappings, mismatches
	report.Counts["unverified_mappings"], report.Counts["duplicate_mapping_ids"] = unverified, duplicateIDs
	for _, metric := range []struct{ label, query string }{
		{"document_relations", `SELECT count(*) FROM main.knowledge_tag_relations r JOIN main.knowledges k ON k.id=r.knowledge_id WHERE k.tenant_id=? AND k.knowledge_base_id=?`},
		{"faq_tag_references", `SELECT count(*) FROM main.chunks WHERE tenant_id=? AND knowledge_base_id=? AND chunk_type='faq' AND tag_id<>'' AND deleted_at IS NULL`},
		{"session_config_references", `SELECT count(*) FROM main.sessions WHERE tenant_id=? AND ` + jsonTagReference("agent_config")},
		{"message_config_references", `SELECT count(*) FROM main.messages m JOIN main.sessions s ON s.id=m.session_id WHERE s.tenant_id=? AND ` + jsonTagReference("m.execution_context")},
		{"agent_config_references", `SELECT count(*) FROM main.custom_agents WHERE tenant_id=? AND ` + jsonTagReference("config")},
	} {
		query := metric.query
		if strings.Contains(query, "scoped_ids") {
			query = `WITH scoped_ids AS (SELECT id FROM main.knowledge_tags WHERE tenant_id=?1 AND knowledge_base_id=?2
UNION SELECT tag_id FROM ` + mapping + ` WHERE tenant_id=CAST(?1 AS TEXT) AND knowledge_base_id=?2) ` + strings.Replace(query, "tenant_id=?", "tenant_id=?1", 1)
		}
		var n int
		if err := tx.QueryRowContext(ctx, query, tenant, kb).Scan(&n); err != nil {
			if strings.Contains(err.Error(), "no such table") || strings.Contains(err.Error(), "no such column") {
				report.Unavailable = append(report.Unavailable, metric.label)
				continue
			}
			return report, fmt.Errorf("inventory %s: %w", metric.label, err)
		}
		report.Counts[metric.label] = n
	}
	return report, nil
}

func jsonTagReference(field string) string {
	return `EXISTS (SELECT 1 FROM json_tree(CASE WHEN json_valid(` + field + `) THEN ` + field + ` ELSE '{}' END) j
JOIN scoped_ids t ON t.id=j.atom WHERE j.type='text')`
}
