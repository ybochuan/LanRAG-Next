package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/attachmentworkbench"
)

func TestAttachmentNotifierPostsNativeBellPayload(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/notifications/internal/review-alert" || r.Header.Get("X-AgentRAG-Management-Key") == "" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	n := &attachmentNotifier{coreURL: server.URL, key: "0123456789012345678901234567890123456789012345678901234567890",
		client: server.Client(), stateDir: t.TempDir()}
	tasks := attachmentworkbench.TaskList{
		Total: 2,
		Documents: []attachmentworkbench.TaskDocument{{
			ParentID: "doc-1", ParentTitle: "上门服务管理办法", ParentFileName: "main.docx", Count: 2,
			Items: []attachmentworkbench.TaskItem{{ID: "annex-1", Reasons: []string{"name_review"}}},
		}},
	}
	if !n.deliver(context.Background(), attachmentworkbench.Scope{Tenant: 7, KB: "kb"}, tasks, "fingerprint", nil) {
		t.Fatal("delivery must succeed")
	}
	if got["kind"] != "lifecycle.attachment_due" || got["source_id"] != "fingerprint" || got["knowledge_base_id"] != "kb" || got["tenant_id"] != float64(7) {
		t.Fatalf("wrong payload: %+v", got)
	}
	if link, _ := got["link"].(string); link != "/platform/lifecycle?tab=reviews&kb=kb&task=attachments&document=doc-1&attachment=1" {
		t.Fatalf("wrong link: %s", link)
	}
}

func TestAttachmentNotifierOnlyPostsNewTasksAcrossRestart(t *testing.T) {
	var got []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		got = append(got, payload)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	dir := t.TempDir()
	restart := func() *attachmentNotifier {
		return &attachmentNotifier{coreURL: server.URL, key: "fixture-key", client: server.Client(), stateDir: dir}
	}
	ctx := context.Background()
	scope := attachmentworkbench.Scope{Tenant: 7, KB: "kb"}
	report := func(code string) { t.Errorf("unexpected delivery report %s", code) }
	makeTasks := func(ids ...string) attachmentworkbench.TaskList {
		result := attachmentworkbench.TaskList{Total: len(ids)}
		for _, id := range ids {
			result.Documents = append(result.Documents, attachmentworkbench.TaskDocument{ParentID: "parent-" + id, Items: []attachmentworkbench.TaskItem{{ID: id}}})
		}
		return result
	}
	restart().updateScope(ctx, scope, makeTasks("a", "b"), report)
	if len(got) != 1 || got[0]["link"] != "/platform/lifecycle?tab=reviews&kb=kb&task=attachments" ||
		got[0]["title"] != "2 个附件待确认" {
		t.Fatalf("wrong group delivery: %+v", got)
	}
	restart().updateScope(ctx, scope, makeTasks("b", "a"), report)
	restart().updateScope(ctx, scope, makeTasks("a"), report)
	restart().updateScope(ctx, scope, makeTasks("a"), report)
	if len(got) != 1 {
		t.Fatalf("unchanged or reduced queues caused a new notification: %+v", got)
	}
	restart().updateScope(ctx, scope, makeTasks("a", "c"), report)
	capped := makeTasks("a")
	capped.Truncated = true
	restart().updateScope(ctx, scope, capped, report)
	restart().updateScope(ctx, scope, makeTasks("a", "c"), report)
	restart().updateScope(ctx, scope, makeTasks(), report)
	restart().updateScope(ctx, scope, makeTasks("a"), report)
	if len(got) != 3 {
		t.Fatalf("expected only the initial, newly added and new-cycle notices: %+v", got)
	}
}
