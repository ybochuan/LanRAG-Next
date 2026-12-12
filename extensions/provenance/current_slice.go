package provenance

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// An empty currentVersion JOIN is not proof that a document was never
// versioned. Reject orphaned versions, legacy evidence, publication links,
// attachment children and policies that require a fixed source. Membership,
// labels and the mere presence of another document do not confer authority.
const nativeOnlySource = `SELECT 1 WHERE 1` + independentSourceGuard + `
 AND NOT EXISTS (SELECT 1 FROM ext_document_version WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_lineage_node WHERE tenant_id=?1 AND knowledge_base_id=?2 AND native_id=?3 AND node_type='document_version')
 AND NOT EXISTS (SELECT 1 FROM ext_provenance_sources WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_provenance_source_heads WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_supplement_declarations WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_supplement_cross_parents WHERE tenant_id=?1 AND parent_knowledge_base_id=?2 AND parent_document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_supplement_parents WHERE tenant_id=?1 AND knowledge_base_id=?2 AND parent_document_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_clause_relations WHERE tenant_id=?1 AND knowledge_base_id=?2 AND ?3 IN(document_id,target_document_id))
 AND NOT EXISTS (SELECT 1 FROM ext_attachment_links WHERE tenant_id=?1 AND knowledge_base_id=?2 AND attachment_id=?3)
 AND NOT EXISTS (SELECT 1 FROM ext_attachment_delete_intents WHERE tenant_id=?1 AND knowledge_base_id=?2 AND document_id=?3)`

func completeNativeChunks(fs []InputEvidence) bool {
	body, revision := map[string]bool{}, map[string]bool{}
	for _, f := range fs {
		switch f.Field {
		case "content":
			body[f.ChunkID] = true
		case "content_revision":
			revision[f.ChunkID] = true
		}
	}
	return len(body) > 0 && maps.Equal(body, revision)
}

// Usually the verified component digests already prove a simple upload.
// A non-empty metadata object or a non-default channel requires a live,
// scoped identity check; an attachment never becomes a standalone source.
func nativeOnlyTx(ctx context.Context, tx *sql.Tx, s Scope, doc string, missing *UnregisteredSliceSource, d NativeAttachmentIdentity) bool {
	if !missing.ReadyText {
		return false
	}
	if !missing.PlainUpload {
		if d.ID != doc || d.IsAttachment || d.ImportID != "" || d.ParentDocumentID != "" || d.ExtractedSHA256 != "" ||
			d.ParseStatus != "completed" || d.EnableStatus != "enabled" || sliceFileDigest(d.FileHash) != missing.FileHashDigest ||
			sliceFileDigest(d.Channel) != missing.ChannelDigest || sliceFileDigest(d.Title) != missing.TitleDigest ||
			strings.HasPrefix(d.Channel, contract.RevisionPublicationChannelPrefix) || strings.HasPrefix(d.Channel, contract.SplitPublicationChannelPrefix) {
			return false
		}
		held, e := store.LegacyPublicationHeldTx(ctx, tx, s.TenantID, s.KnowledgeBaseID, doc, d.Channel, d.Title)
		if e != nil || held {
			return false
		}
	}
	var n int
	return tx.QueryRowContext(ctx, nativeOnlySource, args(s, doc)...).Scan(&n) == nil
}

func (r *Runs) currentMetadata(ctx context.Context, s Scope, docs []string, missing map[string]*UnregisteredSliceSource, checklist bool) (map[string]NativeAttachmentIdentity, error) {
	if !checklist && !slices.ContainsFunc(docs, func(d string) bool { return missing[d] != nil && !missing[d].PlainUpload }) {
		return nil, nil
	}
	reader, ok := r.verifier.(sliceAttachmentReader)
	if !ok {
		return nil, ErrUnavailable
	}
	rows, e := reader.SliceAttachmentDocuments(ctx, s, docs)
	if e != nil {
		return nil, e
	}
	out := map[string]NativeAttachmentIdentity{}
	for _, d := range rows {
		if d.TenantID != s.TenantID || d.KnowledgeBaseID != s.KnowledgeBaseID || out[d.ID].ID != "" || !slices.Contains(docs, d.ID) {
			return nil, ErrEvidence
		}
		out[d.ID] = d
	}
	return out, nil
}

func omittedCurrentChild(ctx context.Context, tx *sql.Tx, s Scope, q SliceRequest, checklist bool, d, parent NativeAttachmentIdentity, parentVersion string, missing *UnregisteredSliceSource) bool {
	if !d.IsAttachment || parent.ID == "" || parent.IsAttachment || d.ID == parent.ID || parentVersion == "" {
		return false
	}
	if checklist {
		ok, err := checklistChildTx(ctx, tx, s, d.ID, parent.ID)
		return err == nil && ok
	}
	return q.AllowAncillaryOmission && missing != nil && d.FileHash != "" && d.ParseStatus == "completed" && d.EnableStatus == "enabled" &&
		sliceFileDigest(d.FileHash) == missing.FileHashDigest && parent.FileHash != "" && parent.ParseStatus == "completed" && parent.EnableStatus == "enabled" &&
		checkAncillaryTx(ctx, tx, s, d, parent, parentVersion) == nil
}

// checkCurrentSlice keeps the legacy request budget, one final read snapshot
// and a single correction selection. Quarantine at the document boundary:
// neither a failed sibling nor an absent optional version vetoes good text.
func (r *Runs) checkCurrentSlice(ctx context.Context, s Scope, q SliceRequest, v readOnlySliceVerifier, byDoc map[string][]InputEvidence, chunks map[[2]string]bool) (SliceResult, error) {
	var zero SliceResult
	docs := slices.Sorted(maps.Keys(byDoc))
	checklist := q.ParentChecklist && len(docs) > 1 && slices.ContainsFunc(q.Grants, func(g relatedGrant) bool { return g.KB == s.KnowledgeBaseID && g.Whole })
	missing := map[string]*UnregisteredSliceSource{}
	refs := map[string]SourceRef{}
	offline := false
	for _, doc := range docs {
		ref, err := v.VerifySliceDocument(ctx, s, doc, byDoc[doc])
		var m *UnregisteredSliceSource
		switch {
		case err == nil && ref.DocumentID == doc && id(ref.VersionID):
			refs[doc] = ref
		case errors.As(err, &m) && digest(m.FileHashDigest):
			missing[doc] = m
		case errors.Is(err, ErrUnavailable):
			offline = true
		}
	}
	live, e := r.currentMetadata(ctx, s, docs, missing, checklist)
	offline = offline || errors.Is(e, ErrUnavailable)
	// Record prerequisites per source to avoid cross-document contamination.
	prepared := map[string]map[dependencies.SourceRef]bool{}
	proofs := map[dependencies.SourceRef]bool{}
	err := r.db.View(ctx, func(tx *sql.Tx) error {
		for _, doc := range docs {
			ref, ok := refs[doc]
			if !ok {
				continue
			}
			deps, err := r.slicePinsTx(ctx, tx, s, []SourceRef{ref}, q.Grants)
			if err != nil {
				continue
			}
			prepared[doc] = deps
			for p := range deps {
				proofs[p] = p.KnowledgeBaseID == s.KnowledgeBaseID && refs[p.DocumentID].VersionID == p.VersionID
			}
			if len(proofs) > 64 {
				return ErrInvalid
			}
		}
		return nil
	})
	if err != nil {
		return zero, err
	}
	for p, verified := range proofs {
		if verified {
			continue
		}
		got, e := v.VerifySliceDocument(ctx, Scope{s.TenantID, p.KnowledgeBaseID}, p.DocumentID, nil)
		offline = offline || errors.Is(e, ErrUnavailable)
		proofs[p] = e == nil && got == (SourceRef{p.DocumentID, p.VersionID})
	}
	out := SliceResult{CurrentEvidence: true, Versions: map[string]string{}, Status: "checked_no_match"}
	err = r.db.View(ctx, func(tx *sql.Tx) error {
		now := r.now().UTC()
		fresh, ok := r.ledger.authority.(FreshAuthority)
		if !ok {
			return ErrUnavailable
		}
		for p, verified := range proofs {
			scope := Scope{s.TenantID, p.KnowledgeBaseID}
			proofs[p] = verified && fresh.VerifyCurrentTx(ctx, tx, scope, []SourceRef{{p.DocumentID, p.VersionID}}) == nil && sliceActiveTx(ctx, tx, scope, p.DocumentID, now)
		}
		for doc, deps := range prepared {
			ref := refs[doc]
			current, e := r.slicePinsTx(ctx, tx, s, []SourceRef{ref}, q.Grants)
			if e != nil || !maps.Equal(current, deps) {
				continue
			}
			valid := true
			for p := range deps {
				valid = valid && proofs[p]
			}
			if valid {
				out.Versions[doc] = ref.VersionID
			}
		}
		for _, doc := range docs {
			if out.Versions[doc] != "" {
				continue
			}
			d := live[doc]
			parent := live[d.ParentDocumentID]
			active := sliceActiveTx(ctx, tx, s, doc, now)
			switch {
			case active && missing[doc] != nil && completeNativeChunks(byDoc[doc]) && nativeOnlyTx(ctx, tx, s, doc, missing[doc], d):
				out.CurrentDocumentIDs = append(out.CurrentDocumentIDs, doc)
			case (active || checklist) && omittedCurrentChild(ctx, tx, s, q, checklist, d, parent, out.Versions[parent.ID], missing[doc]):
				out.OmittedAncillaryDocumentIDs = append(out.OmittedAncillaryDocumentIDs, doc)
			default:
				out.UnavailableDocumentIDs = append(out.UnavailableDocumentIDs, doc)
			}
		}
		if len(out.Versions)+len(out.CurrentDocumentIDs) == 0 {
			if offline {
				return ErrUnavailable
			}
			return ErrEvidence
		}
		if len(out.Versions) == 0 || q.correctionsOff {
			out.DeadlinePolicy = deadlineEvidencePolicy
			return nil
		}
		var pins []corrections.SlicePin
		for pair := range chunks {
			if version := out.Versions[pair[0]]; version != "" {
				pins = append(pins, corrections.SlicePin{DocumentID: pair[0], VersionID: version, ChunkID: pair[1]})
			}
		}
		return sliceCorrectionsTx(ctx, tx, s, q, now, pins, &out)
	})
	if err != nil {
		return zero, err
	}
	return out, nil
}
