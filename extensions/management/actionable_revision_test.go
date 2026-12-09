package management

import (
	"encoding/json"
	"testing"
)

func TestRevisionTaskSelectorPreservesRevisionHistoryAndScope(t *testing.T) {
	s := fixture(t)
	queue := `{"action":"business_revision_list","tenant_id":7,"knowledge_base_id":"kb","state":"workbench-actionable"}`
	w := call(s, queue, s.key)
	var q struct {
		Data struct {
			State string
			Items []any
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Data.State != "workbench-actionable" || q.Data.Items == nil {
		t.Fatalf("queue: %d %s", w.Code, w.Body.String())
	}
	var history struct{ Data []any }
	for _, query := range []string{`{"action":"business_revision_list","tenant_id":7,"knowledge_base_id":"kb"}`, `{"action":"business_revision_list","tenant_id":7,"knowledge_base_id":"kb","state":"workbench-actionable","business":{"id":"revision-1"}}`} {
		r := call(s, query, s.key)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &history) != nil || history.Data == nil {
			t.Fatalf("history/record: %d %s", r.Code, r.Body.String())
		}
	}
	if r := call(s, `{"action":"business_revision_list","tenant_id":8,"knowledge_base_id":"kb","state":"workbench-actionable"}`, s.key); r.Code != 403 {
		t.Fatalf("cross tenant: %d", r.Code)
	}
	if r := call(s, `{"action":"business_revision_publish","tenant_id":7,"knowledge_base_id":"kb","state":"workbench-actionable","business":{"id":"revision-1"}}`, s.key); r.Code != 403 {
		t.Fatalf("read-only mutation: %d", r.Code)
	}
}
