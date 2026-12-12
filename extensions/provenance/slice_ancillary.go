package provenance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// UnregisteredSliceSource is returned only after a native snapshot and all requested
// fields matched, but there was no observed head. It does not authorize any content.
type UnregisteredSliceSource struct {
	FileHashDigest, ChannelDigest, TitleDigest string
	ReadyText, PlainUpload                     bool
}

func (*UnregisteredSliceSource) Error() string { return "native source has no observed version" }
func (*UnregisteredSliceSource) Unwrap() error { return ErrEvidence }

// NativeAttachmentIdentity includes only fields required to check a current binding.
type NativeAttachmentIdentity struct {
	ID, KnowledgeBaseID, FileHash, ParentDocumentID, ImportID, ExtractedSHA256 string
	TenantID                                                                   uint64
	IsAttachment                                                               bool
	ParseStatus, EnableStatus, Channel, Title                                  string
}

type sliceAttachmentReader interface {
	SliceAttachmentDocuments(context.Context, Scope, []string) ([]NativeAttachmentIdentity, error)
}

func sliceFileDigest(h string) string {
	b, _ := json.Marshal(h)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// Only called for an opted-in, mixed native slice. One native lookup for all
// candidates, never an enumeration; IDs originated in the authorized request.
func (r *Runs) ancillaryMetadata(ctx context.Context, s Scope, absent map[string]string, versions map[string]string) (map[string]NativeAttachmentIdentity, error) {
	reader, ok := r.verifier.(sliceAttachmentReader)
	if !ok || len(versions) == 0 {
		return nil, ErrEvidence
	}
	ids := make([]string, 0, len(versions)+len(absent))
	for d := range versions {
		ids = append(ids, d)
	}
	for d := range absent {
		ids = append(ids, d)
	}
	sort.Strings(ids)
	rows, e := reader.SliceAttachmentDocuments(ctx, s, ids)
	if e != nil {
		return nil, e
	}
	live := map[string]NativeAttachmentIdentity{}
	for _, d := range rows {
		if d.TenantID != s.TenantID || d.KnowledgeBaseID != s.KnowledgeBaseID || live[d.ID].ID != "" || versions[d.ID] == "" && absent[d.ID] == "" {
			return nil, ErrEvidence
		}
		live[d.ID] = d
	}
	for id, h := range absent {
		d := live[id]
		parent := live[d.ParentDocumentID]
		if !d.IsAttachment || d.ID == d.ParentDocumentID || d.FileHash == "" || d.ParseStatus != "completed" || d.EnableStatus != "enabled" || sliceFileDigest(d.FileHash) != h || versions[d.ParentDocumentID] == "" || parent.ID == "" || parent.IsAttachment || parent.FileHash == "" || parent.ParseStatus != "completed" || parent.EnableStatus != "enabled" {
			return nil, ErrEvidence
		}
	}
	return live, nil
}

// Check in the final read transaction: exact current ownership/parent version,
// no invalidation, and no independent policy or correction that could change the answer.
// Even a verified omission conveys no read authority or model-visible document fields.
func checkAncillaryTx(ctx context.Context, tx *sql.Tx, s Scope, d, parent NativeAttachmentIdentity, parentVersion string) error {
	var header, kind, importID, sha string
	e := tx.QueryRowContext(ctx, `SELECT json_extract(x.snapshot_json,'$.header_fields.file_hash'),a.evidence_kind,a.import_id,a.attachment_sha256 FROM ext_attachment_links a
 JOIN ext_document_version_family f ON (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)=(a.tenant_id,a.knowledge_base_id,a.parent_document_id,?7)
 JOIN ext_source_snapshot_evidence x ON (x.tenant_id,x.knowledge_base_id,x.version_node_id)=(f.tenant_id,f.knowledge_base_id,f.current_version_node_id)
 WHERE (a.tenant_id,a.knowledge_base_id,a.attachment_id,a.parent_document_id,a.attachment_file_hash,a.parent_file_hash)=(?1,?2,?3,?4,?5,?6)
 AND a.submitted=1 AND a.retired_at IS NULL AND a.removed_at IS NULL AND a.detached_at IS NULL AND a.cleanup_started=0
 AND NOT EXISTS (SELECT 1 FROM ext_attachment_delete_intents WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id IN (?3,?4))
`+independentSourceGuard, fmt.Sprint(s.TenantID), s.KnowledgeBaseID, d.ID, parent.ID, d.FileHash, parent.FileHash, parentVersion).Scan(&header, &kind, &importID, &sha)
	if e != nil || header != sliceFileDigest(parent.FileHash) {
		return ErrEvidence
	}
	if !(kind == store.AttachmentUploadEvidence && importID != "" && d.ImportID == importID || kind == store.AttachmentLegacyEvidence && d.ImportID == "" && sha != "" && d.ExtractedSHA256 == sha) {
		return ErrEvidence
	}
	return nil
}

// Only classify a child already present with its native parent. A stale or
// unreadable file is never read here. BoundAttachmentCards independently
// requires current parent pins, both file hashes and download authorization.
func checklistChildTx(ctx context.Context, tx *sql.Tx, s Scope, child, parent string) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ext_attachment_links a
 WHERE (a.tenant_id,a.knowledge_base_id,a.attachment_id,a.parent_document_id)=(?1,?2,?3,?4)
 AND a.submitted=1 AND a.retired_at IS NULL AND a.removed_at IS NULL AND a.detached_at IS NULL AND a.cleanup_started=0
`+independentSourceGuard+`)`, fmt.Sprint(s.TenantID), s.KnowledgeBaseID, child, parent).Scan(&ok)
	return ok, err
}

const independentSourceGuard = ` AND NOT EXISTS (SELECT 1 FROM ext_document_version_family WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_supplement_current WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_document_relations WHERE tenant_id=?1 AND status='active' AND ((knowledge_base_id,document_id)=(?2,?3) OR (target_knowledge_base_id,target_document_id)=(?2,?3)))
 AND NOT EXISTS (SELECT 1 FROM ext_repeal_notices WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3 AND status<>'revoked')
 AND NOT EXISTS (SELECT 1 FROM ext_feedback_corrections WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3 AND superseded_by IS NULL)
 AND NOT EXISTS (SELECT 1 FROM ext_qa_feedback WHERE tenant_id=?1 AND knowledge_base_id=?2 AND status='approved' AND rating IN ('supplement','correction') AND json_extract(feedback_anchor,'$.document_id')=?3)`
