package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
)

// RelatedDocument is a currently active relationship without document content. It is
// scoped to the knowledge base of the related document, which may differ from
// the source document's knowledge base for normative relations.
type RelatedDocument struct {
	KnowledgeBaseID string               `json:"knowledge_base_id"`
	DocumentID      string               `json:"document_id"`
	EdgeType        string               `json:"edge_type"`
	Confidence      float64              `json:"confidence"`
	Direction       string               `json:"direction"`
	RelationID      string               `json:"-"`
	Revision        int64                `json:"-"`
	Reference       *AttachmentReference `json:"-"`
}

// RelatedDocumentPin binds a relation to the observed version of its other end.
type RelatedDocumentPin struct {
	RelatedDocument
	VersionID string
}

// ReadRelatedDocumentPinsTx reads at most 101 candidate edges in the caller's
// snapshot. The extra row lets callers reject an oversized result rather than
// expose an arbitrary subset. Callers must still verify both endpoint versions.
func ReadRelatedDocumentPinsTx(ctx context.Context, tx *sql.Tx, tenant uint64, kb, document, version string, readableKBs []string) ([]RelatedDocumentPin, error) {
	tenantID := strconv.FormatUint(tenant, 10)
	args := make([]any, 0, 26)
	for i := 0; i < 6; i++ {
		args = append(args, tenantID, kb, document, version)
		if i < 2 {
			args = append(args, version)
		}
	}
	query := relatedSQL
	if readableKBs != nil {
		allowed, _ := json.Marshal(readableKBs)
		query = "SELECT * FROM (" + query + ") WHERE related_kb IN (SELECT value FROM json_each(?))"
		args = append(args, string(allowed))
	}
	rows, err := tx.QueryContext(ctx, query+" LIMIT 101", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pins []RelatedDocumentPin
	for rows.Next() {
		var pin RelatedDocumentPin
		var evidence sql.NullString
		if err := rows.Scan(&pin.KnowledgeBaseID, &pin.DocumentID, &pin.EdgeType, &pin.Confidence, &pin.Direction,
			&pin.VersionID, &pin.RelationID, &pin.Revision, &evidence); err != nil {
			return nil, err
		}
		if evidence.Valid {
			if err := json.Unmarshal([]byte(evidence.String), &pin.Reference); err != nil {
				return nil, err
			}
		}
		pins = append(pins, pin)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return pins, nil
}

// IsAttachmentPresentationRevisionTx compares two known source versions in the caller's snapshot.
func IsAttachmentPresentationRevisionTx(ctx context.Context, tx *sql.Tx, previous, current string) (bool, error) {
	var matches bool
	err := tx.QueryRowContext(ctx, "SELECT "+AttachmentPresentationRevisionSQL("?", "?"), previous, current).Scan(&matches)
	return matches, err
}

// A confirmed family suggestion passed the scoring policy recorded at its
// review. Manual relationship candidates retain the original global minimum.
const relatedConfidenceSQL = `(r.edge_type<>'related_to' OR r.confidence>=0.7 OR EXISTS(
	SELECT 1 FROM ext_family_suggestions s WHERE s.tenant_id=r.tenant_id AND s.knowledge_base_id=r.knowledge_base_id
	AND s.applied_id=r.relation_id AND s.edge_type='related_to' AND s.status='confirmed'
	AND s.source_version_id=r.source_version_id AND s.target_version_id=r.target_version_id))`

var relatedSQL = `SELECT target_knowledge_base_id AS related_kb,target_document_id,edge_type,confidence,'outgoing',target_version_id,r.relation_id,r.revision,r.attachment_reference_json FROM ext_document_relations r WHERE tenant_id=? AND knowledge_base_id=? AND document_id=? AND (source_version_id=? OR (edge_type='template_for' AND ` + AttachmentPresentationRevisionSQL("r.source_version_id", "?") + `)) AND status='active' AND ` + relatedConfidenceSQL + `
 UNION SELECT knowledge_base_id,document_id,edge_type,confidence,'incoming',source_version_id,r.relation_id,r.revision,r.attachment_reference_json FROM ext_document_relations r WHERE tenant_id=? AND target_knowledge_base_id=? AND target_document_id=? AND (target_version_id=? OR (edge_type='template_for' AND ` + AttachmentPresentationRevisionSQL("r.target_version_id", "?") + `)) AND status='active' AND ` + relatedConfidenceSQL + `
 UNION SELECT c.knowledge_base_id,p.parent_document_id,'supplements',1,'outgoing',p.parent_version_node_id,'',0,NULL FROM ext_supplement_current c JOIN ext_supplement_declarations d ON d.tenant_id=c.tenant_id AND d.knowledge_base_id=c.knowledge_base_id AND d.document_id=c.document_id AND d.declaration_id=c.declaration_id AND d.revision=c.revision AND d.status='active' JOIN ext_supplement_parents p ON p.declaration_id=d.declaration_id AND p.tenant_id=d.tenant_id AND p.knowledge_base_id=d.knowledge_base_id WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=? AND d.child_version_node_id=?
 UNION SELECT c.knowledge_base_id,c.document_id,'supplements',1,'incoming',d.child_version_node_id,'',0,NULL FROM ext_supplement_current c JOIN ext_supplement_declarations d ON d.tenant_id=c.tenant_id AND d.knowledge_base_id=c.knowledge_base_id AND d.document_id=c.document_id AND d.declaration_id=c.declaration_id AND d.revision=c.revision AND d.status='active' JOIN ext_supplement_parents p ON p.declaration_id=d.declaration_id AND p.tenant_id=d.tenant_id AND p.knowledge_base_id=d.knowledge_base_id WHERE c.tenant_id=? AND c.knowledge_base_id=? AND p.parent_document_id=? AND p.parent_version_node_id=?
 UNION SELECT cp.parent_knowledge_base_id,cp.parent_document_id,'supplements',1,'outgoing',cp.parent_version_node_id,'',0,NULL FROM ext_supplement_current c JOIN ext_supplement_declarations d ON d.tenant_id=c.tenant_id AND d.knowledge_base_id=c.knowledge_base_id AND d.document_id=c.document_id AND d.declaration_id=c.declaration_id AND d.revision=c.revision AND d.status='active' JOIN ext_supplement_cross_parents cp ON cp.declaration_id=d.declaration_id AND cp.tenant_id=d.tenant_id AND cp.knowledge_base_id=d.knowledge_base_id WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=? AND d.child_version_node_id=?
 UNION SELECT cp.knowledge_base_id,cp.document_id,'supplements',1,'incoming',d.child_version_node_id,'',0,NULL FROM ext_supplement_current c JOIN ext_supplement_declarations d ON d.tenant_id=c.tenant_id AND d.knowledge_base_id=c.knowledge_base_id AND d.document_id=c.document_id AND d.declaration_id=c.declaration_id AND d.revision=c.revision AND d.status='active' JOIN ext_supplement_cross_parents cp ON cp.declaration_id=d.declaration_id AND cp.tenant_id=d.tenant_id AND cp.knowledge_base_id=d.knowledge_base_id WHERE cp.tenant_id=? AND cp.parent_knowledge_base_id=? AND cp.parent_document_id=? AND cp.parent_version_node_id=?`
