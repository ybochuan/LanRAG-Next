package attachmentworkbench

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

type revisionFile struct{ Name, Digest string }

// DOCX annex names are assigned by extraction order, not attachment identity.
var generatedAnnexName = regexp.MustCompile(`^annex-[0-9]+[.]docx$`)

type RevisionAttachmentChange struct {
	Status   string `json:"status"`
	Previous string `json:"previous,omitempty"`
	Next     string `json:"next,omitempty"`
}

type RevisionAttachmentComparison struct {
	Complete      bool                       `json:"complete"`
	Changes       []RevisionAttachmentChange `json:"changes"`
	SourceVersion string                     `json:"source_version_id"`
	TargetVersion string                     `json:"target_version_id"`
}

func compareRevisionFiles(old, next []revisionFile, complete bool) []RevisionAttachmentChange {
	name := func(v revisionFile) string { return strings.ToLower(strings.TrimSpace(v.Name)) }
	index := func(files []revisionFile, key func(revisionFile) string) map[string][]int {
		m := map[string][]int{}
		for i, f := range files {
			if k := key(f); k != "" {
				m[k] = append(m[k], i)
			}
		}
		return m
	}
	digest := func(f revisionFile) string { return f.Digest }
	oldD, nextD := index(old, digest), index(next, digest)
	oldN, nextN := index(old, name), index(next, name)
	pairs, statuses := map[int]int{}, map[int]string{}
	used := map[int]bool{}
	for i, f := range old {
		if d := nextD[f.Digest]; len(oldD[f.Digest]) == 1 && len(d) == 1 {
			pairs[i], statuses[i], used[d[0]] = d[0], "retained", true
		}
	}
	for i, f := range old {
		if _, ok := pairs[i]; ok {
			continue
		}
		if n := nextN[name(f)]; len(oldN[name(f)]) == 1 && len(n) == 1 && !used[n[0]] && f.Digest != next[n[0]].Digest && !generatedAnnexName.MatchString(name(f)) {
			pairs[i], statuses[i], used[n[0]] = n[0], "replacement_candidate", true
		}
	}
	out := make([]RevisionAttachmentChange, 0, len(old)+len(next))
	for i, f := range old {
		row := RevisionAttachmentChange{Previous: f.Name, Status: "unverified"}
		if j, ok := pairs[i]; ok {
			row.Status, row.Next = statuses[i], next[j].Name
		} else if complete && len(nextN[name(f)]) == 0 && len(nextD[f.Digest]) == 0 && len(oldN[name(f)]) == 1 {
			row.Status = "review_removed"
		}
		out = append(out, row)
	}
	for i, f := range next {
		if used[i] {
			continue
		}
		row := RevisionAttachmentChange{Next: f.Name, Status: "unverified"}
		if complete && len(oldN[name(f)]) == 0 && len(oldD[f.Digest]) == 0 && len(nextN[name(f)]) == 1 {
			row.Status = "added"
		}
		out = append(out, row)
	}
	return out
}

func revisionFileEvidence(raw, evidence, root, fileHash string, scope business.Publication, doc string) bool {
	var snapshot lineage.Snapshot
	hash := sha256.Sum256([]byte(raw))
	file := sha256.Sum256([]byte(strconv.Quote(fileHash)))
	return fileHash != "" && hex.EncodeToString(hash[:]) == evidence && json.Unmarshal([]byte(raw), &snapshot) == nil &&
		snapshot.Validate(scope.Scope, doc) == nil && snapshot.RootHash == root &&
		snapshot.HeaderFields["file_hash"] == hex.EncodeToString(file[:])
}

// CompareRevision only reads native originals and stored, exact version evidence.
// It never calls publish, imports an attachment, or modifies ownership.
func (s *Service) CompareRevision(ctx context.Context, p business.Publication, readable []string) (RevisionAttachmentComparison, error) {
	out := RevisionAttachmentComparison{Changes: []RevisionAttachmentChange{}, SourceVersion: p.SourceVersionID, TargetVersion: p.TargetVersionID}
	if s == nil || s.db == nil || s.importer == nil || s.client == nil {
		return out, business.ErrUnavailable
	}
	scope := Scope{Tenant: p.Scope.TenantID, KB: p.Scope.KnowledgeBaseID, ReadableKBs: readable}
	docs, err := s.documents(ctx, scope, p.SourceDocumentID, p.TargetDocumentID)
	if err != nil {
		return out, err
	}
	source, target := docs[p.SourceDocumentID], docs[p.TargetDocumentID]
	if source.ID == "" || target.ID == "" || source.IsAttachment || target.IsAttachment ||
		source.ParseStatus != "completed" || target.ParseStatus != "completed" {
		return out, store.ErrAttachmentConflict
	}
	err = s.db.View(ctx, func(tx *sql.Tx) error {
		for _, pin := range []struct{ doc, version, fileHash string }{
			{source.ID, p.SourceVersionID, source.FileHash}, {target.ID, p.TargetVersionID, target.FileHash},
		} {
			var raw, evidence, root string
			err := tx.QueryRowContext(ctx, `SELECT e.snapshot_json,e.evidence_hash,v.content_hash
				FROM ext_source_snapshot_evidence e JOIN ext_document_version v USING (tenant_id,knowledge_base_id,version_node_id)
				WHERE v.tenant_id=? AND v.knowledge_base_id=? AND v.document_id=? AND v.version_node_id=?
				  AND length(CAST(e.snapshot_json AS BLOB)) <= 2097152`, strconv.FormatUint(scope.Tenant, 10), scope.KB, pin.doc, pin.version).Scan(&raw, &evidence, &root)
			if err != nil || !revisionFileEvidence(raw, evidence, root, pin.fileHash, p, pin.doc) {
				return store.ErrAttachmentConflict
			}
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	old, oldOK := s.importer.RevisionManifest(ctx, scope.Tenant, scope.KB, source.ID, source.FileHash)
	next, nextOK := s.importer.RevisionManifest(ctx, scope.Tenant, scope.KB, target.ID, target.FileHash)
	oldFiles, nextFiles := make([]revisionFile, 0, len(old)), make([]revisionFile, 0, len(next))
	for _, v := range old {
		oldFiles = append(oldFiles, revisionFile{v.FileName, v.Fingerprint})
	}
	for _, v := range next {
		nextFiles = append(nextFiles, revisionFile{v.FileName, v.Fingerprint})
	}

	// Read existing linked files separately; a file uploaded by hand or a
	// template link never becomes a deletion candidate when extraction omits it.
	list, err := s.List(ctx, scope, source.ID)
	if err != nil {
		return out, err
	}
	if list.Parent != source.ID || list.ParentVersion != source.FileHash {
		return out, store.ErrAttachmentConflict
	}
	kind := map[string]string{}
	err = s.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT attachment_id,source_kind,attachment_file_hash
			FROM ext_attachment_links WHERE tenant_id=? AND knowledge_base_id=? AND parent_document_id=? AND parent_file_hash=?
			AND removed_at IS NULL AND detached_at IS NULL AND attachment_id IS NOT NULL`,
			fmt.Sprint(scope.Tenant), scope.KB, source.ID, source.FileHash)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, mode, hash string
			if err := rows.Scan(&id, &mode, &hash); err != nil {
				return err
			}
			kind[id+":"+hash] = mode
		}
		return rows.Err()
	})
	if err != nil {
		return out, err
	}
	now, err := s.documents(ctx, scope, source.ID, target.ID)
	if err != nil {
		return out, err
	}
	for _, v := range []struct{ id, hash string }{{source.ID, source.FileHash}, {target.ID, target.FileHash}} {
		if d := now[v.id]; d.ID != v.id || d.FileHash != v.hash || d.IsAttachment || d.ParseStatus != "completed" {
			return out, store.ErrAttachmentConflict
		}
	}
	out.Complete = oldOK && nextOK
	out.Changes = compareRevisionFiles(oldFiles, nextFiles, out.Complete)
	for _, item := range list.Items {
		if item.State == "deleting" || item.State == "detached" || item.State == "removed" {
			continue
		}
		mode := ""
		switch {
		case item.RelationType == "template_for" && item.State == "current":
			mode = "shared_template"
		case item.RelationType == "attachment_of" && kind[item.ID+":"+item.Version] == "uploaded":
			mode = "manual"
		}
		if mode != "" {
			out.Changes = append(out.Changes, RevisionAttachmentChange{Status: mode, Previous: item.Title})
		}
	}
	return out, nil
}
