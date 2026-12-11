package attachmentworkbench

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

func TestTasksKeepOtherParentsWhenRemovingAcrossBatches(t *testing.T) {
	const count, kb = 130, "kb"
	hash, childHash, fingerprint := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 64)
	var rows []map[string]any
	parents := map[string]map[string]any{}
	id := func(kind string, i int) string { return fmt.Sprintf("%s-%03d", kind, i) }
	var semantics []store.AttachmentSemantic
	ctx := t.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(t.TempDir(), "ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < count; i++ {
			parent, child, importID := id("parent", i), id("child", i), id("import", i)
			parents[parent] = map[string]any{"id": parent, "knowledge_base_id": kb, "tenant_id": 7,
				"title": parent, "file_name": parent + ".docx", "file_hash": hash}
			rows = append(rows, parents[parent], map[string]any{"id": child, "knowledge_base_id": kb, "tenant_id": 7,
				"title": "annex.docx", "file_name": "annex.docx", "file_hash": childHash,
				"metadata": map[string]string{"is_attachment": "true", "parent_document_id": parent, "attachment_import_id": importID}})
			var detached any
			if i == 0 || i == count-1 {
				detached = "2026-12-11"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO ext_attachment_links
				(import_id,tenant_id,knowledge_base_id,parent_document_id,parent_file_hash,attachment_sha256,attachment_file_hash,
				attachment_id,submitted,created_at,detached_at)
				VALUES(?,'7',?,?,?,?,?,?,1,'2026-12-11',?)`, importID, kb, parent, hash, fingerprint, childHash, child, detached); err != nil {
				return err
			}
			semantics = append(semantics, store.AttachmentSemantic{AttachmentID: child, TenantID: 7, KnowledgeBaseID: kb,
				ParentDocumentID: parent, ParentFileHash: hash, ParentTitle: parent, OriginalFilename: "annex.docx", DisplayName: "Proposed title",
				AttachmentSequence: 1, MappingStatus: "candidate", IndexPolicy: "default"})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveAttachmentSemantics(ctx, semantics); err != nil {
		t.Fatal(err)
	}

	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/knowledge-bases/" + kb + "/knowledge":
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
			if page < 1 || size < 1 || (page-1)*size >= len(rows) {
				http.Error(w, "bad page", 400)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows[(page-1)*size : min(page*size, len(rows))],
				"total": len(rows), "page": page, "page_size": size})
		case "/api/v1/knowledge/batch":
			out := []map[string]any{}
			for _, id := range r.URL.Query()["ids"] {
				if row := parents[id]; row != nil {
					out = append(out, row)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": out})
		default:
			http.NotFound(w, r)
		}
	}))
	defer core.Close()
	client, err := weknora.NewClient(core.URL, "fixture", 7)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := New(db, client, nil).Tasks(ctx, Scope{Tenant: 7, KB: kb})
	if err != nil || tasks.Truncated || tasks.Total != count-2 || len(tasks.Documents) != count-2 {
		t.Fatalf("total=%d documents=%d truncated=%v err=%v", tasks.Total, len(tasks.Documents), tasks.Truncated, err)
	}
	for i, parent := range tasks.Documents {
		if parent.ParentID != id("parent", i+1) || len(parent.Items) != 1 || parent.Items[0].ID != id("child", i+1) {
			t.Fatalf("wrong result at index %d: %+v", i, parent)
		}
	}
}
