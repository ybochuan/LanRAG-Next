package retrieval

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type directedFixture struct{ docs []weknora.AttachmentDocument }

func (s *directedFixture) AttachmentDocuments(_ context.Context, _ []string, ids []string) (out []weknora.AttachmentDocument, err error) {
	for _, d := range s.docs {
		if slices.Contains(ids, d.ID) {
			out = append(out, d)
		}
	}
	return
}
func (s *directedFixture) ListAttachmentDocuments(context.Context, string) ([]weknora.AttachmentDocument, error) {
	panic("full KB enumeration")
}
func TestBoundCardsRequireCurrentReceiptAndVersion(t *testing.T) {
	ctx := t.Context()
	db, e := store.Open(ctx, filepath.Join(t.TempDir(), "s.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, id := range []string{"parent", "child"} {
		_, e = lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: id, TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: id, ToState: lifecycle.Active, Reason: "test", OccurredAt: time.Now()})
		if e != nil {
			t.Fatal(e)
		}
	}
	ph, ch := strings.Repeat("a", 32), strings.Repeat("b", 32)
	importID, e := db.PrepareAttachmentImport(ctx, 7, "kb-a", "parent", ph, strings.Repeat("c", 64), ch)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.ClaimAttachmentUpload(ctx, importID); e != nil {
		t.Fatal(e)
	}
	if e = db.BindAttachments(ctx, 7, "kb-a", "parent", ph, []store.AttachmentBinding{{ImportID: importID, AttachmentID: "child"}}); e != nil {
		t.Fatal(e)
	}
	body, _ := json.Marshal(ph)
	snap := fmt.Sprintf(`{"header_fields":{"file_hash":"%x"}}`, sha256.Sum256(body))
	e = db.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			"INSERT INTO ext_lineage_node VALUES ('ver','7','kb-a','document_version','parent','now')",
			"INSERT INTO ext_document_version_family VALUES ('fam','7','kb-a','parent','','ver','ver',1,'now','now')",
			"INSERT INTO ext_document_version (version_node_id,tenant_id,knowledge_base_id,family_id,document_id,content_hash,observation_sequence,lifecycle_event_id,source_format,created_at) VALUES('ver','7','kb-a','fam','parent','" + strings.Repeat("a", 64) + "',1,'parent','test','now')",
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		_, err := tx.Exec("INSERT INTO ext_source_snapshot_evidence VALUES('7','kb-a','ver',?,?)", snap, strings.Repeat("f", 64))
		return err
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Write(ctx, func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO ext_attachment_confirmations VALUES(?,?,?,?,?,?,1,'FORM','p1','Attachment 1: FORM',1)", "7", "kb-a", "parent", ph, "child", ch)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	p, _ := NewPolicy(db, 7, []string{"kb-a"})
	s := &directedFixture{[]weknora.AttachmentDocument{{ID: "parent", TenantID: 7, KnowledgeBaseID: "kb-a", FileHash: ph, EnableStatus: "enabled", ParseStatus: "completed"}, {ID: "child", TenantID: 7, KnowledgeBaseID: "kb-a", FileHash: ch, FileName: "form.txt", IsAttachment: true, ParentDocumentID: "parent", ImportID: importID}}}
	p.WithAttachments(s)
	check := func(version string, want int) {
		t.Helper()
		got, e := p.BoundAttachmentCards(ctx, 7, "kb-a", map[string]string{"parent": version})
		if (e != nil && want > 0) || len(got["parent"]) != want {
			t.Fatalf("%s: %+v %v", version, got, e)
		}
		if want > 0 && (got["parent"][0].KnowledgeID != "child" || got["parent"][0].MappingStatus != "manual" || got["parent"][0].AttachmentSequence != 1) {
			t.Fatal(got)
		}
	}
	check("ver", 1)
	check("wrong", 0)
	s.docs[1].FileHash = strings.Repeat("d", 32)
	check("ver", 0)
	s.docs[1].FileHash = ch
	s.docs[0].FileHash = strings.Repeat("e", 32)
	check("ver", 0)
	s.docs[0].FileHash = ph
	if e = db.Write(ctx, func(tx *sql.Tx) error { _, e := tx.Exec("UPDATE ext_attachment_links SET retired_at='now'"); return e }); e != nil {
		t.Fatal(e)
	}
	check("ver", 0)
}
