package weknora

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// This exercises the real client with Core's public page contract and verifies
// that applying a smaller page size restarts at offset zero, not mid-scan.
func TestAttachmentListPageBudget(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		bigSecond, invalidSecond bool
		want                     []string
	}{
		{"regular", false, false, []string{"250:1", "250:2"}},
		{"oversized page restarts", true, false, []string{"250:1", "250:2", "100:1", "100:2", "100:3", "100:4"}},
		{"invalid row never downgrades", false, true, []string{"250:1", "250:2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const total = 301
			var mu sync.Mutex
			var seen []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/knowledge-bases/kb-a/knowledge" {
					http.NotFound(w, r)
					return
				}
				size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				mu.Lock()
				seen = append(seen, fmt.Sprintf("%d:%d", size, page))
				mu.Unlock()
				if size != 100 && size != 250 || page < 1 || (page-1)*size >= total {
					http.Error(w, "bad fixture page", http.StatusBadRequest)
					return
				}
				if tc.bigSecond && size == 250 && page == 2 {
					_, _ = w.Write([]byte(strings.Repeat(" ", 4*1024*1024+1)))
					return
				}
				rows := []map[string]any{}
				for i := (page - 1) * size; i < min(page*size, total); i++ {
					kb := "kb-a"
					if tc.invalidSecond && i == total-1 {
						kb = "kb-b"
					}
					meta := map[string]string{}
					if i == 0 || i == total-1 {
						meta = map[string]string{"is_attachment": "true", "parent_document_id": "parent"}
					}
					rows = append(rows, map[string]any{"id": fmt.Sprintf("file-%d", i), "knowledge_base_id": kb, "tenant_id": 7,
						"file_name": "annex.docx", "metadata": meta})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows, "page": page, "page_size": size, "total": total})
			}))
			defer server.Close()
			client, err := NewClient(server.URL, "fixture", 7)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := client.ListAttachmentDocuments(t.Context(), "kb-a")
			if tc.invalidSecond {
				if err == nil || rows != nil {
					t.Fatalf("invalid scope returned data: %v, err %v", rows, err)
				}
			} else if err != nil || len(rows) != 2 || rows[0].ID != "file-0" || rows[1].ID != "file-300" {
				t.Fatalf("expected exact first and last attachment, got %v, err %v", rows, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(seen, tc.want) {
				t.Fatalf("requests = %v, want %v", seen, tc.want)
			}
		})
	}
}
