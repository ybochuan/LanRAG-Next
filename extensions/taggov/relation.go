package taggov

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// RelationProjectionType identifies a business relation tag intent.
const RelationProjectionType = "relation_tag"

// RelationCausation binds relation tag work to a durable relation event.
const RelationCausation = "relation_event"

const relationNamespace = "gov:relation:"

func (p *Projector) projectRelation(ctx context.Context, scope Scope, operation string) error {
	var projected []string
	err := p.writer.applyIntent(ctx, scope, relationNamespace, operation, func(ctx context.Context) ([]Tag, string, error) {
		types, err := p.relationTypes(ctx, scope)
		if err != nil {
			return nil, "", err
		}
		projected = append([]string(nil), types...)
		tags := make([]Tag, 0, len(types))
		for _, edgeType := range types {
			tag, err := p.mapping.Resolve(ctx, scope, relationNamespace+edgeType)
			if err != nil {
				return nil, "", err
			}
			tags = append(tags, tag)
		}
		return tags, "relations:" + strings.Join(types, ","), nil
	})
	if err != nil {
		return err
	}
	current, err := p.relationTypes(ctx, scope)
	if err != nil {
		return err
	}
	if !equalStrings(projected, current) {
		return errors.New("relations changed during projection; retry required")
	}
	return nil
}

func (p *Projector) relationTypes(ctx context.Context, scope Scope) ([]string, error) {
	var types []string
	err := p.db.View(ctx, func(tx *sql.Tx) error {
		var err error
		types, _, err = relationFactsTx(ctx, tx, scope, false)
		return err
	})
	return types, err
}

func relationFactsTx(ctx context.Context, tx *sql.Tx, scope Scope, includeRevoked bool) ([]string, bool, error) {
	status := "status='active'"
	if includeRevoked {
		status = "status IN ('active','revoked')"
	}
	rows, err := tx.QueryContext(ctx, `SELECT edge_type,MAX(status='active')
		FROM ext_document_relations
		WHERE tenant_id=? AND `+status+` AND (
			(knowledge_base_id=? AND document_id=?) OR
			(target_knowledge_base_id=? AND target_document_id=?))
		GROUP BY edge_type ORDER BY edge_type`,
		strconv.FormatUint(scope.TenantID, 10), scope.KnowledgeBaseID, scope.DocumentID,
		scope.KnowledgeBaseID, scope.DocumentID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var types []string
	known := false
	for rows.Next() {
		var edgeType string
		var active bool
		if err := rows.Scan(&edgeType, &active); err != nil {
			return nil, false, err
		}
		known = true
		if active {
			types = append(types, edgeType)
		}
	}
	return types, known, rows.Err()
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
