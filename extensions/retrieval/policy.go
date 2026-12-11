package retrieval

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// Policy permits only known active lifecycle facts in its configured scopes.
// Missing facts are excluded until reconciliation confirms the source document.
type Policy struct {
	db                  *store.DB
	tenant              uint64
	kbs                 map[string]bool
	sources             SourceRefresher
	attachments         AttachmentSource
	attachmentRelations AttachmentRelations
	now                 func() time.Time
}

// SourceRefresher reacquires scoped native evidence; no cached permit is accepted.
type SourceRefresher interface {
	Refresh(context.Context, provenance.Scope, string) (lineage.Version, error)
}

// WithSources installs the production registry before the policy is served.
func (p *Policy) WithSources(s SourceRefresher) *Policy { p.sources = s; return p }

// WithNow installs the governance clock used for time-sensitive cuts; tests
// and business commands must use the same clock as their lifecycle rows.
func (p *Policy) WithNow(now func() time.Time) *Policy {
	if now != nil {
		p.now = now
	}
	return p
}

func dependencyTargets(ctx context.Context, tx *sql.Tx, r contract.BeforeRetrieveRequest) ([]dependencies.Scope, error) {
	placeholders := func(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }
	where := "tenant_id=? AND knowledge_base_id IN (" + placeholders(len(r.KnowledgeBaseIDs)) + ") AND document_id IN (" + placeholders(len(r.KnowledgeIDs)) + ")"
	args := []any{fmt.Sprint(r.TenantID)}
	for _, kb := range r.KnowledgeBaseIDs {
		args = append(args, kb)
	}
	for _, doc := range r.KnowledgeIDs {
		args = append(args, doc)
	}
	both := append(append([]any{}, args...), args...)
	rows, e := tx.QueryContext(ctx, "SELECT knowledge_base_id,document_id FROM ext_supplement_declarations WHERE "+where+" UNION SELECT knowledge_base_id,document_id FROM ext_supplement_current WHERE "+where+" ORDER BY knowledge_base_id,document_id", both...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var targets []dependencies.Scope
	for rows.Next() {
		scope := dependencies.Scope{TenantID: r.TenantID}
		if e = rows.Scan(&scope.KnowledgeBaseID, &scope.DocumentID); e != nil {
			return nil, e
		}
		targets = append(targets, scope)
	}
	return targets, rows.Err()
}

// NewPolicy binds a single tenant and explicit KB allowlist; DB errors never permit.
func NewPolicy(db *store.DB, tenant uint64, kbs []string) (*Policy, error) {
	if db == nil || (contract.Context{TenantID: tenant, KnowledgeBaseIDs: kbs}).ValidateScope() != nil {
		return nil, errors.New("database and explicit policy scopes required")
	}
	p := &Policy{db: db, tenant: tenant, kbs: make(map[string]bool, len(kbs)), now: time.Now}
	for _, kb := range kbs {
		p.kbs[kb] = true
	}
	return p, nil
}

// ExcludedDocumentIDs returns a subset of the supplied native-authorized IDs.
// If the same ID ambiguously appears in multiple requested KBs, any non-active
// record wins. No document metadata or out-of-scope IDs enter the response.
func (p *Policy) ExcludedDocumentIDs(ctx context.Context, r contract.BeforeRetrieveRequest) ([]string, error) {
	if r.Validate() != nil || r.TenantID != p.tenant {
		return nil, errors.New("invalid retrieval policy scope")
	}
	for _, kb := range r.KnowledgeBaseIDs {
		if !p.kbs[kb] {
			return nil, errors.New("retrieval KB outside policy scope")
		}
	}
	if len(r.KnowledgeIDs) == 0 {
		return []string{}, ctx.Err()
	}
	attachmentDocs, err := p.attachmentDocuments(ctx, r)
	if err != nil {
		return nil, err
	}
	attachmentParents, err := p.attachmentParents(ctx, r, attachmentDocs)
	if err != nil {
		return nil, err
	}
	// Collect only dependencies of native-authorized targets, refresh outside the
	// final read transaction, then compare every pin again in that transaction.
	verified := map[dependencies.Scope]string{}
	var refs []dependencies.Scope
	err = p.db.View(ctx, func(tx *sql.Tx) error {
		targets, e := dependencyTargets(ctx, tx, r)
		if e != nil {
			return e
		}
		seen := map[dependencies.Scope]bool{}
		for _, scope := range targets {
			a, e := dependencies.LoadTx(ctx, tx, scope)
			if e != nil {
				return e
			}
			for _, ref := range a.Sources {
				s := dependencies.Scope{TenantID: scope.TenantID, KnowledgeBaseID: ref.KnowledgeBaseID, DocumentID: ref.DocumentID}
				// The native request remains the only answer candidate list. Dependency
				// identity is an internal proof and uses the configured authority of the
				// pinned parent, never the KB of a child that happened to refer to it.
				if p.kbs[s.KnowledgeBaseID] && !seen[s] && len(refs) < 256 {
					seen[s] = true
					refs = append(refs, s)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, scope := range refs {
		if p.sources == nil {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		v, e := p.sources.Refresh(ctx, provenance.Scope{TenantID: scope.TenantID, KnowledgeBaseID: scope.KnowledgeBaseID}, scope.DocumentID)
		if e != nil || v.DocumentID != scope.DocumentID || v.ID == "" {
			// Do not turn an unavailable parent into permission, or drop an unrelated
			// native hit. The final transaction rejects each dependent with a missing proof.
			continue
		}
		verified[scope] = v.ID
	}
	active := make(map[string]bool, len(r.KnowledgeIDs))
	blocked := make(map[string]bool)
	placeholders := func(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }
	now := p.now().UTC()
	args := []any{now.UnixMilli(), fmt.Sprint(r.TenantID)}
	for _, kb := range r.KnowledgeBaseIDs {
		args = append(args, kb)
	}
	for _, id := range r.KnowledgeIDs {
		args = append(args, id)
	}
	err = p.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT c.document_id,c.knowledge_base_id,
			CASE WHEN `+store.LifecycleReadableSQL+` AND NOT `+store.PublicationTargetPendingSQL+` AND NOT `+store.FamilyReplacementDueSQL+` THEN c.state ELSE '' END,
			COALESCE(`+store.PublishedPublicationChannelSQL+`,''),a.effective_from,a.effective_until
			FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+store.LifecycleAnnotationJoinSQL+`
			WHERE c.tenant_id=? AND c.knowledge_base_id IN (`+placeholders(len(r.KnowledgeBaseIDs))+`)
			AND c.document_id IN (`+placeholders(len(r.KnowledgeIDs))+`)`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, kb, state, publishedChannel string
			var from, until sql.NullString
			if err = rows.Scan(&id, &kb, &state, &publishedChannel, &from, &until); err != nil {
				rows.Close()
				return err
			}
			if doc, ok := attachmentDocs[id]; ok && (doc.KnowledgeBaseID != kb || !publicationChannelReadable(doc.Channel, publishedChannel)) {
				state = ""
			}
			effective, _ := store.EffectiveAt(now, from, until)
			if state == "active" && effective {
				active[id] = true
			} else {
				blocked[id] = true
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		targets, e := dependencyTargets(ctx, tx, r)
		if e != nil {
			return e
		}
		for _, scope := range targets {
			a, e := dependencies.LoadTx(ctx, tx, scope)
			if e != nil {
				return e
			}
			if a.ReadBlocked(now) {
				blocked[scope.DocumentID] = true
			}
			for _, ref := range a.Sources {
				s := dependencies.Scope{TenantID: scope.TenantID, KnowledgeBaseID: ref.KnowledgeBaseID, DocumentID: ref.DocumentID}
				if actual, ok := verified[s]; !ok || actual != ref.VersionID {
					blocked[scope.DocumentID] = true
				}
			}
		}
		if p.attachments == nil {
			return nil
		}
		owners, err := store.AttachmentOwnershipsTx(ctx, tx, r.TenantID, r.KnowledgeIDs)
		if err != nil {
			return err
		}
		for _, id := range r.KnowledgeIDs {
			d, ok := attachmentDocs[id]
			if !ok || d.EnableStatus != "" && d.EnableStatus != "enabled" || d.ParseStatus != "" && d.ParseStatus != "completed" {
				blocked[id] = true
				continue
			}
			held, e := store.LegacyPublicationHeldTx(ctx, tx, d.TenantID, d.KnowledgeBaseID, d.ID, d.Channel, d.Title)
			if e != nil {
				return e
			}
			if held {
				blocked[id] = true
				continue
			}
			owner, linked := owners[id]
			parent := attachmentParents[d.ParentDocumentID]
			if linked || d.ImportID != "" {
				receiptMatches := owner.EvidenceKind == store.AttachmentUploadEvidence && owner.ImportID == d.ImportID ||
					owner.EvidenceKind == store.AttachmentLegacyEvidence && d.ImportID == "" && owner.AttachmentSHA256 == d.ExtractedSHA256
				if !linked || owner.Historical || !d.IsAttachment || !receiptMatches || owner.KnowledgeBaseID != d.KnowledgeBaseID ||
					owner.ParentDocumentID != d.ParentDocumentID || owner.ParentFileHash != parent.FileHash ||
					owner.AttachmentFileHash != d.FileHash {
					blocked[id] = true
					continue
				}
			}
			if d.IsAttachment {
				if !validAttachmentParent(d, parent) {
					blocked[id] = true
					continue
				}
				permit, e := attachmentParentActive(ctx, tx, r.TenantID, parent, now)
				if e != nil {
					return e
				}
				if !permit {
					blocked[id] = true
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	excluded := make([]string, 0)
	for _, id := range r.KnowledgeIDs {
		if !active[id] || blocked[id] {
			excluded = append(excluded, id)
		}
	}
	return excluded, nil
}
