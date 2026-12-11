package attachmentworkbench

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/parser/attachment"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type revisionSnapshotReader map[string]lineage.Snapshot

func (r revisionSnapshotReader) Capture(_ context.Context, _ provenance.Scope, doc string) (lineage.Snapshot, error) {
	return r[doc], nil
}

func revisionSnapshot(s provenance.Scope, doc, fileHash string) lineage.Snapshot {
	digest := func(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
	fields := strings.Fields("type title description source channel parse_status summary_status profile enable_status file_name folder_path file_type file_size file_hash metadata custom_metadata created_at")
	sort.Strings(fields)
	header := map[string]string{"file_hash": digest(fileHash), "parse_status": digest("completed")}
	pairs := make([][2]string, 0, len(fields))
	for _, field := range fields {
		if header[field] == "" {
			header[field] = digest("")
		}
		pairs = append(pairs, [2]string{field, header[field]})
	}
	result := lineage.Snapshot{Scheme: lineage.Scheme, TenantID: s.TenantID, KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: doc,
		HeaderFields: header, HeaderHash: digest(pairs), Chunks: []lineage.ChunkLeaf{{ID: "chunk", ContentHash: digest("fixture"), FieldsHash: digest("fields")}}}
	result.RootHash = digest(struct {
		Scheme   string              `json:"scheme"`
		Tenant   uint64              `json:"tenant_id"`
		KB       string              `json:"knowledge_base_id"`
		Document string              `json:"document_id"`
		Header   string              `json:"header_hash"`
		Chunks   []lineage.ChunkLeaf `json:"chunks"`
	}{result.Scheme, result.TenantID, result.KnowledgeBaseID, result.DocumentID, result.HeaderHash, result.Chunks})
	return result
}

func TestRevisionAttachmentComparisonReadsPinnedOriginalsWithoutWrites(t *testing.T) {
	makeDoc := func(members ...string) []byte {
		var body bytes.Buffer
		w := zip.NewWriter(&body)
		write := func(name, text string) {
			f, e := w.Create(name)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = f.Write([]byte(text)); e != nil {
				t.Fatal(e)
			}
		}
		write("word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Text</w:t></w:r></w:p></w:body></w:document>`)
		for _, m := range members {
			write("word/embeddings/"+m, "%PDF-1.4\n"+m)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return body.Bytes()
	}
	src := map[string][]byte{"old": makeDoc("retain.pdf", "remove.pdf"), "new": makeDoc("retain.pdf", "add.pdf"), "partial": makeDoc("retain.pdf", "unsupported.bin")}
	scope := provenance.Scope{TenantID: 7, KnowledgeBaseID: "kb"}
	hash := map[string]string{}
	reads := revisionSnapshotReader{}
	db, err := store.OpenDurable(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for id, data := range src {
		hash[id] = fmt.Sprintf("%x", md5.Sum(data))
		reads[id] = revisionSnapshot(scope, id, hash[id])
		if _, e := lifecycle.NewStore(db).Append(t.Context(), lifecycle.Event{EventID: "event-" + id, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: id, ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now().UTC()}); e != nil {
			t.Fatal(e)
		}
	}
	registry := lineage.NewRegistry(db, reads)
	p := business.Publication{Scope: scope, SourceDocumentID: "old", TargetDocumentID: "new", Binary: true}
	v, err := registry.Refresh(t.Context(), scope, "old")
	if err != nil {
		t.Fatal(err)
	}
	p.SourceVersionID = v.ID
	v, err = registry.Refresh(t.Context(), scope, "new")
	if err != nil {
		t.Fatal(err)
	}
	p.TargetVersionID = v.ID
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(405)
			return
		}
		if r.URL.Path == "/api/v1/knowledge/batch" {
			rows := []map[string]any{}
			for _, id := range r.URL.Query()["ids"] {
				if _, ok := hash[id]; ok {
					rows = append(rows, map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": "kb", "title": id, "file_name": id + ".docx", "file_hash": hash[id], "parse_status": "completed", "enable_status": "enabled"})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows})
			return
		}
		if r.URL.Path == "/api/v1/knowledge-bases/kb/knowledge" {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": []any{}, "total": 0, "page": 1, "page_size": json.Number(r.URL.Query().Get("page_size"))})
			return
		}
		for id, b := range src {
			if r.URL.Path == "/api/v1/knowledge/"+id+"/download" {
				_, _ = w.Write(b)
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	client, err := weknora.NewClient(srv.URL, "fixture", 7)
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, client, attachment.NewImporter(client, []string{"kb"}).WithSemantics(db))

	got, err := s.CompareRevision(t.Context(), p, []string{"kb"})
	if err != nil || !got.Complete || len(got.Changes) != 3 {
		t.Fatalf("comparison=%+v err=%v", got, err)
	}
	for i, want := range []string{"retained", "review_removed", "added"} {
		if got.Changes[i].Status != want {
			t.Fatalf("comparison=%+v", got)
		}
	}
	p.TargetVersionID = p.SourceVersionID
	if _, e := s.CompareRevision(t.Context(), p, []string{"kb"}); e == nil {
		t.Fatal("wrong pinned document version accepted")
	}
	v, err = registry.Refresh(t.Context(), scope, "partial")
	if err != nil {
		t.Fatal(err)
	}
	p.TargetDocumentID, p.TargetVersionID = "partial", v.ID
	got, err = s.CompareRevision(t.Context(), p, []string{"kb"})
	if err != nil || got.Complete || len(got.Changes) != 2 || got.Changes[0].Status != "retained" || got.Changes[1].Status != "unverified" {
		t.Fatalf("incomplete extraction must not propose removal: comparison=%+v err=%v", got, err)
	}
}
