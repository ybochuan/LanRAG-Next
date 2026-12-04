package business

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/business/related"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/outbox"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
)

// Related is a current, scoped relationship without document content.
type Related = store.RelatedDocument

func score(p Payload) (float64, error) {
	for _, v := range []float64{p.Similarity, p.Declaration, p.Structure} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return 0, ErrInvalid
		}
	}
	return .6*p.Similarity + .25*p.Declaration + .15*p.Structure, nil
}

func navigationRelation(kind string) bool {
	switch kind {
	case "cites", "implements", "template_for", "explains_more", "reading_note":
		return true
	default:
		return false
	}
}

func declarableRelation(kind string) bool {
	return kind == "amends" || kind == "interprets" || kind == "related_to" || navigationRelation(kind)
}

func validRelationListFilters(kind, status string) bool {
	if !declarableRelation(kind) {
		switch kind {
		case "", "repeals", "exception_to", "conflicts_with", "attachment_of", "supplements":
		default:
			return false
		}
	}
	switch status {
	case "", "candidate", "active", "revoked", "pending_review", "scheduled", "applied", "needs_review",
		"awaiting_resolution", "resolved", "linked", "attachment_removed", "attachment_retired",
		"attachment_cleanup_retry", "attachment_cleanup_pending", "supplement_declared":
		return true
	default:
		return false
	}
}

func addRelationReviewReasons(ctx context.Context, tx *sql.Tx, tenant uint64, now time.Time, rows []map[string]any) error {
	for _, row := range rows {
		kind, _ := row["edge_type"].(string)
		if row["status"] != "active" || !declarableRelation(kind) {
			continue
		}
		sourceKB, _ := row["knowledge_base_id"].(string)
		sourceDoc, _ := row["document_id"].(string)
		sourceVersion, _ := row["source_version_id"].(string)
		targetKB, _ := row["target_knowledge_base_id"].(string)
		targetDoc, _ := row["target_document_id"].(string)
		targetVersion, _ := row["target_version_id"].(string)
		reason, err := lineage.RelationReviewReasonTx(ctx, tx, tenant, kind,
			lineage.RelationPin{KnowledgeBaseID: sourceKB, DocumentID: sourceDoc, VersionID: sourceVersion},
			lineage.RelationPin{KnowledgeBaseID: targetKB, DocumentID: targetDoc, VersionID: targetVersion}, now)
		if err != nil {
			return err
		}
		if reason != "" {
			row["review_reason"] = reason
		}
	}
	return nil
}

func relationTargetScope(source provenance.Scope, targetKB string) provenance.Scope {
	return provenance.Scope{TenantID: source.TenantID, KnowledgeBaseID: targetKB}
}

func relationTargetKB(c Command) string {
	if c.Payload.TargetKnowledgeBaseID != "" {
		return c.Payload.TargetKnowledgeBaseID
	}
	return c.Scope.KnowledgeBaseID
}

// AttachmentTemplates returns current, same-library templates for one parent.
func (s *Service) AttachmentTemplates(ctx context.Context, scope provenance.Scope, parent string) ([]retrieval.AttachmentTemplate, error) {
	related, err := s.QueryRelated(ctx, scope, parent)
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, lineage.ErrSourceMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var templates []retrieval.AttachmentTemplate
	for _, row := range related {
		if row.KnowledgeBaseID == scope.KnowledgeBaseID && row.EdgeType == "template_for" && row.Direction == "incoming" {
			templates = append(templates, retrieval.AttachmentTemplate{DocumentID: row.DocumentID, Reference: row.Reference})
		}
	}
	return templates, nil
}

func (s *Service) relation(ctx context.Context, c Command) (Result, error) {
	p := c.Payload
	var source, target string
	var targetKB string
	var targetScope provenance.Scope
	var e error
	if c.Action == "relation_declare" {
		if !validID(p.DocumentID) || !validID(p.TargetDocumentID) || p.DocumentID == p.TargetDocumentID || !declarableRelation(p.EdgeType) {
			return Result{}, ErrInvalid
		}
		targetKB = relationTargetKB(c)
		if !validID(targetKB) {
			return Result{}, ErrInvalid
		}
		targetScope = relationTargetScope(c.Scope, targetKB)
		if targetKB != c.Scope.KnowledgeBaseID {
			if navigationRelation(p.EdgeType) {
				return Result{}, ErrInvalid
			}
			if p.EdgeType == "related_to" && !p.SecondConfirmation {
				return Result{}, ErrInvalid
			}
		}
		source, e = s.verify(ctx, c.Scope, p.DocumentID)
		if e != nil {
			return Result{}, e
		}
		target, e = s.verify(ctx, targetScope, p.TargetDocumentID)
		if e != nil {
			return Result{}, e
		}
	}
	return s.transact(ctx, c, func(tx *sql.Tx) (Result, error) {
		out := Result{ID: c.ID, Revision: c.ExpectedRevision + 1}
		var doc, dst, kind, status, sv, tv string
		var rev int64
		var confidence float64
		var edgeID, crossEdgeID sql.NullString
		if c.Action == "relation_declare" {
			if c.ExpectedRevision != 0 {
				return Result{}, ErrConflict
			}
			if e = s.current(ctx, tx, c.Scope, p.DocumentID, source); e != nil {
				return Result{}, e
			}
			if e = s.current(ctx, tx, targetScope, p.TargetDocumentID, target); e != nil {
				return Result{}, e
			}
			if p.EdgeType == "explains_more" || p.EdgeType == "reading_note" {
				var duplicate bool
				err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ext_document_relations
					WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?
					AND target_knowledge_base_id=? AND target_document_id=? AND edge_type=?
					AND source_version_id=? AND target_version_id=? AND status='active')`,
					args(c.Scope, p.DocumentID, targetKB, p.TargetDocumentID, p.EdgeType, source, target)...).Scan(&duplicate)
				if err != nil {
					return Result{}, err
				}
				if duplicate {
					return Result{}, ErrConflict
				}
			}
			if p.EdgeType == "template_for" {
				var blocked bool
				e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ext_attachment_delete_intents
					WHERE tenant_id=? AND knowledge_base_id=? AND document_id IN (?,?))
					OR EXISTS(SELECT 1 FROM ext_attachment_links WHERE tenant_id=? AND attachment_id=? AND removed_at IS NULL)
					OR EXISTS(SELECT 1 FROM ext_document_relations WHERE tenant_id=? AND knowledge_base_id=? AND target_knowledge_base_id=?
					AND document_id=? AND target_document_id=? AND edge_type='template_for' AND status='active'
					AND (source_version_id=? OR `+store.AttachmentPresentationRevisionSQL("ext_document_relations.source_version_id", "?")+`)
					AND (target_version_id=? OR `+store.AttachmentPresentationRevisionSQL("ext_document_relations.target_version_id", "?")+`))`,
					fmt.Sprint(c.Scope.TenantID), c.Scope.KnowledgeBaseID, p.DocumentID, p.TargetDocumentID,
					fmt.Sprint(c.Scope.TenantID), p.DocumentID, fmt.Sprint(c.Scope.TenantID), c.Scope.KnowledgeBaseID, targetKB,
					p.DocumentID, p.TargetDocumentID, source, source, target, target).Scan(&blocked)
				if e != nil {
					return Result{}, e
				}
				if blocked {
					return Result{}, ErrConflict
				}
			}
			confidence, e = score(p)
			if e != nil {
				return Result{}, e
			}
			out.ID = newID()
			out.Status = "active"
			if p.EdgeType == "related_to" {
				out.Status = "candidate"
			} else {
				confidence = 1
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO ext_document_relations
				(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,target_document_id,
				 source_version_id,target_version_id,edge_type,status,confidence,revision,edge_id,cross_edge_id)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,1,NULL,NULL)`,
				strconv.FormatUint(c.Scope.TenantID, 10), c.Scope.KnowledgeBaseID, out.ID, p.DocumentID, targetKB,
				p.TargetDocumentID, source, target, p.EdgeType, out.Status, confidence); e != nil {
				return Result{}, e
			}
			doc, dst, kind, sv, tv = p.DocumentID, p.TargetDocumentID, p.EdgeType, source, target
		} else {
			if e = tx.QueryRowContext(ctx, `SELECT document_id,target_document_id,target_knowledge_base_id,edge_type,status,
				source_version_id,target_version_id,revision,confidence,edge_id,cross_edge_id
				FROM ext_document_relations WHERE tenant_id=? AND knowledge_base_id=? AND relation_id=?`,
				args(c.Scope, c.ID)...).Scan(&doc, &dst, &targetKB, &kind, &status, &sv, &tv, &rev, &confidence, &edgeID, &crossEdgeID); e != nil || rev != c.ExpectedRevision {
				return Result{}, ErrConflict
			}
			targetScope = relationTargetScope(c.Scope, targetKB)
			if c.Action == "relation_confirm" {
				if status != "candidate" {
					return Result{}, ErrConflict
				}
				if e = s.current(ctx, tx, c.Scope, doc, sv); e != nil {
					return Result{}, e
				}
				if e = s.current(ctx, tx, targetScope, dst, tv); e != nil {
					return Result{}, e
				}
				out.Status = "active"
			} else {
				if status == "revoked" {
					return Result{}, ErrConflict
				}
				out.Status = "revoked"
			}
			if out.Status == "revoked" {
				if _, e = tx.ExecContext(ctx, `UPDATE ext_document_relations SET status=?,revision=?,edge_id=NULL,cross_edge_id=NULL
					WHERE tenant_id=? AND knowledge_base_id=? AND relation_id=?`,
					append([]any{out.Status, out.Revision}, args(c.Scope, c.ID)...)...); e != nil {
					return Result{}, e
				}
			} else if _, e = tx.ExecContext(ctx, `UPDATE ext_document_relations SET status=?,revision=?
				WHERE tenant_id=? AND knowledge_base_id=? AND relation_id=?`,
				append([]any{out.Status, out.Revision}, args(c.Scope, c.ID)...)...); e != nil {
				return Result{}, e
			}
		}
		if out.Status == "active" || out.Status == "revoked" {
			if e = s.enqueueRelationTagsTx(ctx, tx, c.Scope, doc, out.ID, out.Revision); e != nil {
				return Result{}, e
			}
			if e = s.enqueueRelationTagsTx(ctx, tx, targetScope, dst, out.ID, out.Revision); e != nil {
				return Result{}, e
			}
		}
		// Navigation relationships have a business record and audit receipt,
		// but carry no lifecycle or dependency semantics.
		if navigationRelation(kind) {
			return out, nil
		}
		sameKBEdgeID := relationEdgeID(c.Scope, targetScope, sv, tv, kind)
		if out.Status == "active" {
			e = s.activateRelationEdgeTx(ctx, tx, c.Scope, targetScope, out.ID, sv, tv, kind, sameKBEdgeID)
		} else if out.Status == "revoked" {
			if edgeID.Valid {
				if _, e = tx.ExecContext(ctx, `DELETE FROM ext_lineage_edge WHERE edge_id=? AND NOT EXISTS(
					SELECT 1 FROM ext_document_relations WHERE edge_id=?)`, edgeID.String, edgeID.String); e != nil {
					return Result{}, e
				}
			}
			if crossEdgeID.Valid {
				if _, e = tx.ExecContext(ctx, `DELETE FROM ext_lineage_edge_cross_kb WHERE edge_id=? AND NOT EXISTS(
					SELECT 1 FROM ext_document_relations WHERE cross_edge_id=?)`, crossEdgeID.String, crossEdgeID.String); e != nil {
					return Result{}, e
				}
			}
		}
		return out, e
	})
}

func (s *Service) enqueueRelationTagsTx(ctx context.Context, tx *sql.Tx, scope provenance.Scope, document, relationID string, revision int64) error {
	payload, err := json.Marshal(map[string]string{"relation_id": relationID})
	if err != nil {
		return err
	}
	return outbox.EnqueueTx(ctx, tx, outbox.Item{
		ID:              fmt.Sprintf("relation-tag:%s:%s:%d", relationID, document, revision),
		TenantID:        scope.TenantID,
		KnowledgeBaseID: scope.KnowledgeBaseID,
		ProjectionType:  taggov.RelationProjectionType,
		AggregateType:   "document",
		AggregateID:     document,
		CausationType:   taggov.RelationCausation,
		CausationID:     fmt.Sprintf("%s:%d", relationID, revision),
		Payload:         payload,
		CreatedAt:       s.now().UTC(),
	})
}

func relationEdgeID(source, target provenance.Scope, sourceVersion, targetVersion, kind string) string {
	if source.KnowledgeBaseID == target.KnowledgeBaseID {
		return digest([]string{strconvScope(source), sourceVersion, targetVersion, kind})
	}
	return digest([]string{"cross", strconvScope(source), strconvScope(target), sourceVersion, targetVersion, kind})
}

func (s *Service) activateRelationEdgeTx(ctx context.Context, tx *sql.Tx, source, target provenance.Scope, id, sourceVersion, targetVersion, kind, edgeID string) error {
	if source.KnowledgeBaseID == target.KnowledgeBaseID {
		if _, err := tx.ExecContext(ctx, `INSERT INTO ext_lineage_edge VALUES(?,?,?,?,?,?,'governance_critical',?) ON CONFLICT DO NOTHING`,
			append([]any{edgeID}, args(source, sourceVersion, targetVersion, kind, s.now().UTC().Format(time.RFC3339Nano))...)...); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE ext_document_relations SET edge_id=?,cross_edge_id=NULL
			WHERE tenant_id=? AND knowledge_base_id=? AND relation_id=?`,
			append([]any{edgeID}, args(source, id)...)...)
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ext_lineage_edge_cross_kb
		(edge_id,tenant_id,source_knowledge_base_id,source_node_id,target_knowledge_base_id,target_node_id,edge_type,edge_class,created_at)
		VALUES(?,?,?,?,?,?,?,'governance_critical',?) ON CONFLICT DO NOTHING`,
		edgeID, strconv.FormatUint(source.TenantID, 10), source.KnowledgeBaseID, sourceVersion,
		target.KnowledgeBaseID, targetVersion, kind, s.now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE ext_document_relations SET cross_edge_id=?,edge_id=NULL
		WHERE tenant_id=? AND knowledge_base_id=? AND relation_id=?`,
		append([]any{edgeID}, args(source, id)...)...)
	return err
}

func strconvScope(s provenance.Scope) string { return fmt.Sprint(s.TenantID, ":", s.KnowledgeBaseID) }

// QueryRelated checks current versions and lifecycle before exposing confirmed edges.
func (s *Service) QueryRelated(ctx context.Context, scope provenance.Scope, doc string) ([]Related, error) {
	return s.QueryRelatedWithin(ctx, scope, doc, nil)
}

// QueryRelatedWithin applies the native read scope before checking candidates.
func (s *Service) QueryRelatedWithin(ctx context.Context, scope provenance.Scope, doc string, readableKBs []string) ([]Related, error) {
	if !validID(doc) {
		return nil, ErrInvalid
	}
	version, err := s.verify(ctx, scope, doc)
	if err != nil {
		return nil, err
	}
	verifyTarget := func(ctx context.Context, scope provenance.Scope, doc string) (string, bool, error) {
		version, err := s.verify(ctx, scope, doc)
		if errors.Is(err, ErrConflict) || errors.Is(err, lineage.ErrSourceMissing) {
			return "", false, nil
		}
		return version, err == nil, err
	}
	current := func(ctx context.Context, tx *sql.Tx, scope provenance.Scope, doc, version string) (bool, error) {
		err := s.current(ctx, tx, scope, doc, version)
		if errors.Is(err, ErrConflict) {
			return false, nil
		}
		return err == nil, err
	}
	rows, err := related.Query(ctx, s.db, scope, doc, version, readableKBs, verifyTarget, current)
	if errors.Is(err, related.ErrConflict) {
		return nil, ErrConflict
	}
	return rows, err
}
