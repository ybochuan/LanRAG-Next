package weknora

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListAttachmentOwnershipKeepsUnusableRows(t *testing.T) {
	requests := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("X-API-Key") != "secret" || r.Header.Get("X-Tenant-ID") != "7" {
			t.Error("missing API scope")
		}
		if r.URL.Path != "/api/v1/knowledge-bases/kb-a/knowledge" || r.URL.Query().Get("page") != "1" || r.URL.Query().Get("page_size") != "100" {
			t.Errorf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		io.WriteString(w, `{"success":true,"total":5,"page":1,"page_size":100,"data":[
			{"id":"doc-a","tenant_id":7,"knowledge_base_id":"kb-a","file_name":"a.docx","folder_path":"docs","parse_status":"completed","metadata":{}},
			{"id":"att-1","tenant_id":7,"knowledge_base_id":"kb-a","file_name":"annex.docx","folder_path":"attachments","parse_status":"completed","metadata":{"is_attachment":"true","parent_document_id":"doc-a"}},
			{"id":"att-2","tenant_id":7,"knowledge_base_id":"kb-a","metadata":{"is_attachment":"true","parent_document_id":"../escape"}},
			{"id":"att-3","tenant_id":7,"knowledge_base_id":"kb-a","metadata":{"is_attachment":"true","parent_document_id":"att-3"}},
			{"id":"att-4","tenant_id":7,"knowledge_base_id":"kb-a","metadata":{"is_attachment":true,"parent_document_id":"doc-a"}}
		]}`)
	}))
	defer s.Close()
	c, err := NewClient(s.URL, "secret", 7)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.ListAttachmentOwnership(context.Background(), "kb-a")
	if err != nil {
		t.Fatalf("one unusable row must not fail the scan: %v", err)
	}
	if len(rows) != 5 || requests != 1 {
		t.Fatalf("rows=%d requests=%d", len(rows), requests)
	}
	byID := map[string]AttachmentOwnership{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	if row := byID["doc-a"]; row.IsAttachment || row.Reason != "" || row.FileName != "a.docx" || row.FolderPath != "docs" || row.ParseStatus != "completed" || row.TenantID != 7 || row.KnowledgeBaseID != "kb-a" {
		t.Fatalf("plain document decoded wrong: %+v", row)
	}
	if row := byID["att-1"]; !row.IsAttachment || row.ParentDocumentID != "doc-a" || row.Reason != "" {
		t.Fatalf("confirmed attachment decoded wrong: %+v", row)
	}
	if row := byID["att-2"]; !row.IsAttachment || row.Reason != "invalid_attachment_parent" {
		t.Fatalf("an unsafe parent must be reported, not trusted: %+v", row)
	}
	if row := byID["att-3"]; !row.IsAttachment || row.Reason != "invalid_attachment_parent" {
		t.Fatalf("a self parent must be reported: %+v", row)
	}
	if row := byID["att-4"]; row.IsAttachment || row.Reason != "invalid_attachment_metadata" {
		t.Fatalf("a non-string attachment flag must not be trusted: %+v", row)
	}
}

func TestListAttachmentOwnershipRejectsScopeViolations(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"foreign_tenant", `{"success":true,"total":1,"page":1,"page_size":100,"data":[{"id":"att-1","tenant_id":8,"knowledge_base_id":"kb-a","metadata":{}}]}`},
		{"foreign_kb", `{"success":true,"total":1,"page":1,"page_size":100,"data":[{"id":"att-1","tenant_id":7,"knowledge_base_id":"kb-b","metadata":{}}]}`},
		{"duplicate_identity", `{"success":true,"total":2,"page":1,"page_size":100,"data":[{"id":"att-1","tenant_id":7,"knowledge_base_id":"kb-a","metadata":{}},{"id":"att-1","tenant_id":7,"knowledge_base_id":"kb-a","metadata":{}}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, tc.body)
			}))
			defer s.Close()
			c, err := NewClient(s.URL, "secret", 7)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.ListAttachmentOwnership(context.Background(), "kb-a"); err == nil {
				t.Fatal("a scope violation must fail the scan")
			}
		})
	}
}

func TestListAttachmentOwnershipFollowsPages(t *testing.T) {
	rows := make([]map[string]any, 0, 150)
	for i := 0; i < 150; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("doc-%03d", i), "tenant_id": 7, "knowledge_base_id": "kb-a", "metadata": map[string]any{}})
	}
	requests := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		page := 1
		slice := rows[:100]
		if r.URL.Query().Get("page") == "2" {
			page = 2
			slice = rows[100:]
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"success": true, "total": 150, "page": page, "page_size": 100, "data": slice})
	}))
	defer s.Close()
	c, err := NewClient(s.URL, "secret", 7)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.ListAttachmentOwnership(context.Background(), "kb-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 150 || requests != 2 {
		t.Fatalf("rows=%d requests=%d", len(got), requests)
	}
}
