package business

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// RevisionImpactItem keeps the original relation identity and its directly replaced basis.
type RevisionImpactItem struct {
	RelationID            string `json:"relation_id"`
	DocumentID            string `json:"document_id"`
	DocumentTitle         string `json:"document_title"`
	EdgeType              string `json:"edge_type"`
	Direction             string `json:"direction"`
	BasisDocumentID       string `json:"basis_document_id"`
	BasisTitle            string `json:"basis_title"`
	BasisVersionID        string `json:"basis_version_id"`
	ReplacementDocumentID string `json:"replacement_document_id"`
	ReplacementTitle      string `json:"replacement_title"`
	ReplacementVersionID  string `json:"replacement_version_id"`
	ReviewReason          string `json:"review_reason"`
	AttachmentRevisionID  string `json:"attachment_revision_id,omitempty"`
}

// RevisionImpactPage counts only records with all three endpoints visible in the scoped library.
type RevisionImpactPage struct {
	Items []RevisionImpactItem `json:"items"`
	Total int                  `json:"total"`
}

// RevisionImpact reads the existing relation records that still point to an exact published predecessor.
func (s *Service) RevisionImpact(ctx context.Context, c Command, nativePath string) (RevisionImpactPage, error) {
	result := RevisionImpactPage{Items: []RevisionImpactItem{}}
	if s == nil || s.db == nil || nativePath == "" {
		return result, ErrUnavailable
	}
	if err := c.normalizeListPage(); err != nil {
		return result, err
	}
	query := `WITH scope(tenant_id,knowledge_base_id) AS (VALUES (?,?)),
	native_documents AS (
		SELECT s.tenant_id,s.knowledge_base_id,k.id AS document_id,COALESCE(k.title,'') AS title
		FROM scope s JOIN ` + s.db.NativeSchema() + `.knowledges k
			ON k.tenant_id=CAST(s.tenant_id AS INTEGER) AND k.knowledge_base_id=s.knowledge_base_id
		LEFT JOIN ext_document_availability a ON a.tenant_id=s.tenant_id AND a.knowledge_base_id=s.knowledge_base_id AND a.document_id=k.id
		WHERE COALESCE(k.deleted_at,'')='' AND COALESCE(a.status,'active')='active'
		  AND (k.type<>'manual' OR COALESCE(CASE WHEN json_valid(k.metadata) THEN json_extract(k.metadata,'$.status') END,'')<>'draft')
	), readable AS (
		SELECT c.document_id,c.title FROM native_documents c WHERE NOT ` + store.NativePublicationTargetPendingSQL + `
	), impact AS (
		SELECT r.relation_id,r.document_id,src.title AS document_title,r.edge_type,
			r.target_document_id AS basis_document_id,basis.title AS basis_title,e.to_node_id AS basis_version_id,
			v.document_id AS replacement_document_id,replacement.title AS replacement_title,e.from_node_id AS replacement_version_id,COALESCE((
				SELECT MIN(p.proposal_id) FROM ext_revision_proposals p
				WHERE p.tenant_id=r.tenant_id AND p.knowledge_base_id=r.knowledge_base_id
				  AND p.source_document_id=r.target_document_id AND p.source_version_id=e.to_node_id
				  AND p.target_document_id=v.document_id AND p.status IN ('published','superseded')
				  AND p.published_at IS NOT NULL AND p.proposed_patch='' AND p.target_content_hash=e.from_node_id
				  AND NOT EXISTS (SELECT 1 FROM ext_revision_split_parts part
				      WHERE part.tenant_id=p.tenant_id AND part.knowledge_base_id=p.knowledge_base_id AND part.proposal_id=p.proposal_id)
			),'') AS attachment_revision_id
		FROM ` + documentRelationRecords + ` r
		JOIN scope s USING(tenant_id,knowledge_base_id)
		JOIN ext_lineage_edge e ON e.tenant_id=r.tenant_id AND e.knowledge_base_id=r.knowledge_base_id
			AND e.edge_type='supersedes' AND e.to_node_id=json_extract(r.details,'$.target_version_id')
		JOIN ext_document_version v ON v.tenant_id=e.tenant_id AND v.knowledge_base_id=e.knowledge_base_id AND v.version_node_id=e.from_node_id
		JOIN readable src ON src.document_id=r.document_id
		JOIN readable basis ON basis.document_id=r.target_document_id
		JOIN readable replacement ON replacement.document_id=v.document_id
		WHERE r.target_knowledge_base_id=s.knowledge_base_id
		  AND r.status IN ('active','supplement_declared','awaiting_resolution','resolved')
		  AND EXISTS (
			SELECT 1 FROM ext_revision_proposals p
			WHERE p.tenant_id=r.tenant_id AND p.knowledge_base_id=r.knowledge_base_id
			  AND p.source_document_id=r.target_document_id AND p.source_version_id=e.to_node_id
			  AND p.target_document_id=v.document_id AND p.status IN ('published','superseded') AND p.published_at IS NOT NULL
		  )
	)`
	err := s.db.ViewNative(ctx, nativePath, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, query+` SELECT count(*) FROM impact`, args(c.Scope)...).Scan(&result.Total); err != nil {
			return err
		}
		offset := (c.Page - 1) * c.PageSize
		if offset >= result.Total {
			return nil
		}
		rows, err := tx.QueryContext(ctx, query+` SELECT * FROM impact ORDER BY relation_id,replacement_version_id LIMIT ? OFFSET ?`,
			args(c.Scope, c.PageSize, offset)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item := RevisionImpactItem{Direction: "outgoing", ReviewReason: "basis_version_changed"}
			if err := rows.Scan(&item.RelationID, &item.DocumentID, &item.DocumentTitle, &item.EdgeType,
				&item.BasisDocumentID, &item.BasisTitle, &item.BasisVersionID,
				&item.ReplacementDocumentID, &item.ReplacementTitle, &item.ReplacementVersionID, &item.AttachmentRevisionID); err != nil {
				return err
			}
			result.Items = append(result.Items, item)
		}
		return rows.Err()
	})
	if err != nil {
		return RevisionImpactPage{}, errors.Join(ErrUnavailable, err)
	}
	return result, nil
}
