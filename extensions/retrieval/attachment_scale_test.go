package retrieval_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/attachmentworkbench"
	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// TestAttachmentScale records comparable warm timings; enable it explicitly
// so ordinary CI does not spend time on hundreds of synthetic HTTP requests.
func TestAttachmentScale(t *testing.T) {
	if testing.Short() || os.Getenv("LANRAG_ATTACHMENT_SCALE") != "1" {
		t.Skip("set LANRAG_ATTACHMENT_SCALE=1 to run the synthetic baseline")
	}
	const (
		kb     = "11111111-1111-4111-8111-111111111111"
		parent = "22222222-2222-4222-8222-222222222222"
		child  = "33333333-3333-4333-8333-333333333333"
	)
	ctx := t.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(t.TempDir(), "extension.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	for _, id := range []string{parent, child} {
		if _, err := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: id, TenantID: 7, KnowledgeBaseID: kb, DocumentID: id, ToState: lifecycle.Active, Reason: "scale fixture", OccurredAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	parentHash, childHash, sha := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 64)
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ext_attachment_links(import_id,tenant_id,knowledge_base_id,parent_document_id,parent_file_hash,
			attachment_sha256,attachment_file_hash,attachment_id,submitted,created_at,evidence_kind)
			VALUES(?,?,?,?,?,?,?,?,1,?, 'upload_receipt')`, "fixture-import", "7", kb, parent, parentHash, sha, childHash, child, now.Format(time.RFC3339))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveAttachmentSemantics(ctx, []store.AttachmentSemantic{{
		AttachmentID: child, TenantID: 7, KnowledgeBaseID: kb, ParentDocumentID: parent, ParentFileHash: parentHash,
		ParentTitle: "Policy", OriginalFilename: "annex-01.docx", DisplayName: "Approval Form",
		ReferenceTitle: "Appendix 1", AttachmentSequence: 1, MappingStatus: "candidate", MappingConfidence: 0.9, IndexPolicy: "default",
	}}); err != nil {
		t.Fatal(err)
	}
	row := func(id, title, filename, hash string, meta map[string]string) map[string]any {
		return map[string]any{"id": id, "tenant_id": 7, "knowledge_base_id": kb, "title": title, "file_name": filename,
			"file_hash": hash, "parse_status": "completed", "enable_status": "enabled", "metadata": meta}
	}
	parentRow := row(parent, "Policy", "policy.docx", parentHash, nil)
	childRow := row(child, "annex-01.docx", "annex-01.docx", childHash, map[string]string{
		"is_attachment": "true", "parent_document_id": parent, "attachment_import_id": "fixture-import", "attachment_sha256": sha,
	})
	for _, size := range []int{100, 10000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			rows := make([]map[string]any, size)
			rows[0], rows[size-1] = parentRow, childRow
			for i := 1; i < size-1; i++ {
				rows[i] = row(fmt.Sprintf("00000000-0000-4000-8000-%012d", i), "Unrelated", "unrelated.txt", parentHash, nil)
			}
			byID := map[string]map[string]any{parent: parentRow, child: childRow}
			pages := map[int][][]byte{}
			for _, pageSize := range []int{100, 250} {
				for offset := 0; offset < size; offset += pageSize {
					body, err := json.Marshal(map[string]any{"success": true, "data": rows[offset:min(offset+pageSize, size)],
						"total": size, "page": offset/pageSize + 1, "page_size": pageSize})
					if err != nil {
						t.Fatal(err)
					}
					pages[pageSize] = append(pages[pageSize], body)
				}
			}
			var list, batch atomic.Int64
			core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					http.Error(w, "read-only fixture", http.StatusMethodNotAllowed)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/knowledge-bases/" + kb + "/knowledge":
					list.Add(1)
					page, e := strconv.Atoi(r.URL.Query().Get("page"))
					pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
					responses := pages[pageSize]
					if e != nil || page < 1 || page > len(responses) {
						http.Error(w, "bad page", http.StatusBadRequest)
						return
					}
					_, _ = w.Write(responses[page-1])
				case "/api/v1/knowledge/batch":
					batch.Add(1)
					out := []map[string]any{}
					for _, id := range r.URL.Query()["ids"] {
						if value, ok := byID[id]; ok {
							out = append(out, value)
						}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": out})
				default:
					http.NotFound(w, r)
				}
			}))
			defer core.Close()
			client, err := weknora.NewClient(core.URL, "synthetic-key", 7)
			if err != nil {
				t.Fatal(err)
			}
			policy, err := retrieval.NewPolicy(db, 7, []string{kb})
			if err != nil {
				t.Fatal(err)
			}
			policy.WithAttachments(client)
			req := contract.BeforeRetrieveRequest{Context: contract.Context{RequestID: "fixture", SessionID: "scale", Mode: "rag", TenantID: 7, KnowledgeBaseIDs: []string{kb}, KnowledgeIDs: []string{parent}}}
			workbench := attachmentworkbench.New(db, client, nil)
			for _, path := range []struct {
				name string
				run  func()
			}{
				{"qa-attachment-enrichment", func() {
					links, err := policy.AttachmentLinks(ctx, req)
					if err != nil || len(links[parent]) != 1 || links[parent][0].KnowledgeID != child {
						t.Fatalf("links = %v, err = %v", links, err)
					}
				}},
				{"attachment-task-list", func() {
					tasks, err := workbench.Tasks(ctx, attachmentworkbench.Scope{Tenant: 7, KB: kb})
					if err != nil || tasks.Total != 1 || len(tasks.Documents) != 1 || tasks.Documents[0].Items[0].ID != child {
						t.Fatalf("tasks = %+v, err = %v", tasks, err)
					}
				}},
			} {
				for range 5 {
					path.run()
				}
				list.Store(0)
				batch.Store(0)
				const count = 30
				elapsed := make([]time.Duration, count)
				for i := range elapsed {
					start := time.Now()
					path.run()
					elapsed[i] = time.Since(start)
				}
				slices.Sort(elapsed)
				t.Logf("docs=%d path=%s samples=%d list/call=%.1f batch/call=%.1f P50=%v P95=%v", size, path.name, count,
					float64(list.Load())/count, float64(batch.Load())/count, elapsed[14], elapsed[28])
			}
		})
	}
}
