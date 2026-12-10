package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/attachmentworkbench"
)

// attachmentNotifier turns the attachment work queue into native bell
// reminders. A small snapshot beside the database tracks actionable IDs across restarts.
type attachmentNotifier struct {
	coreURL  string
	key      string
	service  *attachmentworkbench.Service
	scopes   []attachmentworkbench.Scope
	client   *http.Client
	stateDir string
}

func newAttachmentNotifier(coreURL, key, dbPath string, service *attachmentworkbench.Service, scopes []attachmentworkbench.Scope) *attachmentNotifier {
	if coreURL == "" || len(key) < 32 || dbPath == "" || service == nil || len(scopes) == 0 {
		return nil
	}
	return &attachmentNotifier{coreURL: coreURL, key: key, service: service, scopes: scopes,
		client: &http.Client{Timeout: 5 * time.Second}, stateDir: dbPath + ".attachment-notices"}
}

func (n *attachmentNotifier) Run(ctx context.Context, report func(string)) {
	if n == nil {
		return
	}
	// Core may still be binding its port during Host startup.
	select {
	case <-ctx.Done():
		return
	case <-time.After(30 * time.Second):
	}
	n.sweep(ctx, report)
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.sweep(ctx, report)
		}
	}
}

func (n *attachmentNotifier) sweep(ctx context.Context, report func(string)) {
	for _, scope := range n.scopes {
		tasks, err := n.service.Tasks(ctx, scope)
		if err != nil {
			if ctx.Err() == nil && report != nil {
				report("attachment_task_scan_failed")
			}
			continue
		}
		n.updateScope(ctx, scope, tasks, report)
	}
}

// updateScope records actionable attachment IDs, not titles or credentials.
func (n *attachmentNotifier) updateScope(ctx context.Context, scope attachmentworkbench.Scope, tasks attachmentworkbench.TaskList, report func(string)) {
	key := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", scope.Tenant, scope.KB)))
	path := filepath.Join(n.stateDir, hex.EncodeToString(key[:])+".json")
	var previous []string
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &previous)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		if report != nil {
			report("attachment_notification_state_read_failed")
		}
		return
	}
	before := make(map[string]bool, len(previous))
	for _, id := range previous {
		before[id] = true
	}
	current := make(map[string]bool)
	added := false
	for _, doc := range tasks.Documents {
		for _, item := range doc.Items {
			id := doc.ParentID + ":" + item.ID
			current[id] = true
			added = added || !before[id]
		}
	}
	// A capped scan does not prove omitted tasks were resolved.
	if tasks.Truncated {
		for id := range before {
			current[id] = true
		}
	}
	next := make([]string, 0, len(current))
	for id := range current {
		next = append(next, id)
	}
	sort.Strings(next)
	if slices.Equal(previous, next) {
		return
	}
	if added && !n.deliver(ctx, scope, tasks, attachmentTaskFingerprint(tasks), report) {
		return
	}
	if err := writeAttachmentNoticeState(path, next); err != nil && report != nil {
		report("attachment_notification_state_write_failed")
	}
}

func writeAttachmentNoticeState(path string, ids []string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encodeErr := json.NewEncoder(file).Encode(ids)
	closeErr := file.Close()
	if err := errors.Join(encodeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func attachmentTaskFingerprint(tasks attachmentworkbench.TaskList) string {
	parts := []string{}
	for _, doc := range tasks.Documents {
		for _, item := range doc.Items {
			parts = append(parts, doc.ParentID+":"+item.ID+":"+strings.Join(item.Reasons, ","))
		}
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:16])
}

func (n *attachmentNotifier) deliver(ctx context.Context, scope attachmentworkbench.Scope, tasks attachmentworkbench.TaskList, fingerprint string, report func(string)) bool {
	count := fmt.Sprint(tasks.Total)
	if tasks.Truncated {
		count += "+"
	}
	title := fmt.Sprintf("%s 个附件待确认", count)
	body := fmt.Sprintf("涉及 %d 份文档，需确认名称、正文引用或标签。", len(tasks.Documents))
	if tasks.Truncated {
		body = "待办较多，请在工作台查看。"
	}
	if len(tasks.Documents) == 1 && !tasks.Truncated {
		name := tasks.Documents[0].ParentTitle
		if name == "" {
			name = tasks.Documents[0].ParentFileName
		}
		if name == "" {
			name = "该文档"
		}
		body = fmt.Sprintf("《%s》：需确认名称、正文引用或标签。", name)
	}
	link := "/platform/lifecycle?tab=reviews&kb=" + url.QueryEscape(scope.KB) + "&task=attachments"
	if len(tasks.Documents) == 1 && !tasks.Truncated {
		link += "&document=" + url.QueryEscape(tasks.Documents[0].ParentID) + "&attachment=1"
	}
	payload, err := json.Marshal(map[string]any{
		"title": title, "content": body, "link": link, "kind": "lifecycle.attachment_due",
		"source_id": fingerprint, "knowledge_base_id": scope.KB, "tenant_id": scope.Tenant,
	})
	if err != nil {
		return false
	}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(2 * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.coreURL+"/api/v1/notifications/internal/review-alert", bytes.NewReader(payload))
		if err != nil {
			return false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-AgentRAG-Management-Key", n.key)
		resp, err := n.client.Do(req)
		if err != nil {
			continue
		}
		status := resp.StatusCode
		resp.Body.Close()
		if status == http.StatusOK {
			return true
		}
	}
	if report != nil {
		report("attachment_notification_failed")
	}
	return false
}
