package retrieval

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// heldAttachmentRows limits the existing permit and presentation code to already
// fetched native identities. No library enumeration, or permission to read body text.
type heldAttachmentRows struct{ docs []weknora.AttachmentDocument }

func (h heldAttachmentRows) AttachmentDocuments(_ context.Context, kbs, ids []string) (out []weknora.AttachmentDocument, err error) {
	for _, d := range h.docs {
		if slices.Contains(kbs, d.KnowledgeBaseID) && slices.Contains(ids, d.ID) {
			out = append(out, d)
		}
	}
	return
}
func (h heldAttachmentRows) ListAttachmentDocuments(_ context.Context, kb string) (out []weknora.AttachmentDocument, err error) {
	for _, d := range h.docs {
		if d.KnowledgeBaseID == kb {
			out = append(out, d)
		}
	}
	return
}

var ErrIncompleteBoundCards = errors.New("incomplete bound attachment lookup")

// BoundAttachmentCards resolves current, concrete ownership for checked parent
// versions; it does not confer read access to text or resolve shared templates.
func (p *Policy) BoundAttachmentCards(ctx context.Context, tenant uint64, kb string, pins map[string]string) (map[string][]contract.RelatedAttachment, error) {
	unavailable := errors.New("bound attachment lookup unavailable")
	if p == nil || p.db == nil || p.attachments == nil || tenant != p.tenant || !p.kbs[kb] || len(pins) == 0 || len(pins) > 32 {
		return nil, unavailable
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var parents []string
	for id, v := range pins {
		if !weknora.ValidID(id) || !weknora.ValidID(v) {
			return nil, unavailable
		}
		parents = append(parents, id)
	}
	raw, _ := json.Marshal(pins)
	type binding struct{ id, parent, ph, ch, header string }
	load := func() ([]binding, error) {
		var out []binding
		err := p.db.View(ctx, func(tx *sql.Tx) error {
			var n int
			if e := tx.QueryRowContext(ctx, `SELECT count(*) FROM json_each(?) pins JOIN ext_document_version_family f ON f.tenant_id=? AND f.knowledge_base_id=? AND f.document_id=pins.key AND f.current_version_node_id=pins.value`, string(raw), fmt.Sprint(tenant), kb).Scan(&n); e != nil {
				return e
			}
			if n != len(pins) {
				return unavailable
			}
			rows, e := tx.QueryContext(ctx, `SELECT a.attachment_id,a.parent_document_id,a.parent_file_hash,a.attachment_file_hash,COALESCE(json_extract(s.snapshot_json,'$.header_fields.file_hash'),'')
 FROM json_each(?) pins JOIN ext_document_version_family f ON f.tenant_id=? AND f.knowledge_base_id=? AND f.document_id=pins.key AND f.current_version_node_id=pins.value
 JOIN ext_source_snapshot_evidence s ON (s.tenant_id,s.knowledge_base_id,s.version_node_id)=(f.tenant_id,f.knowledge_base_id,f.current_version_node_id)
 JOIN ext_attachment_links a ON (a.tenant_id,a.knowledge_base_id,a.parent_document_id)=(f.tenant_id,f.knowledge_base_id,f.document_id)
 WHERE a.attachment_id IS NOT NULL AND a.detached_at IS NULL AND a.removed_at IS NULL AND a.retired_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM ext_attachment_delete_intents d WHERE (d.tenant_id,d.knowledge_base_id,d.document_id)=(a.tenant_id,a.knowledge_base_id,a.attachment_id))
 ORDER BY a.parent_document_id,a.attachment_id LIMIT 257`, string(raw), fmt.Sprint(tenant), kb)
			if e != nil {
				return e
			}
			defer rows.Close()
			for rows.Next() {
				var a binding
				if e = rows.Scan(&a.id, &a.parent, &a.ph, &a.ch, &a.header); e != nil {
					return e
				}
				if len(out) >= 256 {
					return unavailable
				}
				out = append(out, a)
			}
			return rows.Err()
		})
		return out, err
	}
	binds, e := load()
	if e != nil {
		return nil, e
	}
	empty := map[string][]contract.RelatedAttachment{}
	if len(binds) == 0 {
		return empty, nil
	}
	wanted := slices.Clone(parents)
	for _, a := range binds {
		wanted = append(wanted, a.id)
	}
	docs, e := p.attachments.AttachmentDocuments(ctx, []string{kb}, wanted)
	if e != nil {
		return nil, e
	}
	live := map[string]weknora.AttachmentDocument{}
	for _, d := range docs {
		if d.TenantID != tenant || d.KnowledgeBaseID != kb || !slices.Contains(wanted, d.ID) || live[d.ID].ID != "" {
			return nil, unavailable
		}
		live[d.ID] = d
	}
	var held heldAttachmentRows
	for _, id := range parents {
		if d := live[id]; d.ID != "" && !d.IsAttachment {
			held.docs = append(held.docs, d)
		}
	}
	for _, a := range binds {
		parent, child := live[a.parent], live[a.id]
		b, _ := json.Marshal(a.ph)
		if validAttachmentParent(child, parent) && child.IsAttachment && child.ParentDocumentID == a.parent && a.ph != "" && a.ch != "" && parent.FileHash == a.ph && child.FileHash == a.ch && fmt.Sprintf("%x", sha256.Sum256(b)) == a.header {
			held.docs = append(held.docs, child)
		} else {
			return nil, ErrIncompleteBoundCards
		}
	}
	// Per-request copy: no registration through dependency refresh, no template
	// expansions, no native reads while the extension read transaction is held.
	scoped := *p
	scoped.attachments = held
	scoped.sources = nil
	scoped.attachmentRelations = nil
	req := contract.BeforeRetrieveRequest{Context: contract.Context{RequestID: "bound-cards", SessionID: "answer", Mode: "rag", TenantID: tenant, KnowledgeBaseIDs: []string{kb}, KnowledgeIDs: parents}}
	links, e := scoped.AttachmentLinks(ctx, req)
	if e != nil {
		return nil, e
	}
	current, e := load()
	if e != nil || !slices.Equal(binds, current) {
		return nil, unavailable
	}
	for _, cards := range links {
		if len(cards) >= 32 {
			return links, ErrIncompleteBoundCards
		}
	}
	return links, nil
}
