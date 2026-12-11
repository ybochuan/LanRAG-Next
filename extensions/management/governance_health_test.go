package management

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/ingest"
)

type fakeTagHealth struct {
	missing []string
	err     error
}

func (f fakeTagHealth) MissingLifecycleStateTags(context.Context, uint64, string) ([]string, error) {
	return f.missing, f.err
}

func TestGovernanceHealthReturnsTagAndOutboxState(t *testing.T) {
	s := fixture(t).WithTagHealth(fakeTagHealth{missing: []string{"gov:state:active"}})
	w := call(s, `{"action":"governance_health","tenant_id":7,"knowledge_base_id":"kb"}`, s.key)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"blocked":0`) || !strings.Contains(w.Body.String(), "gov:state:active") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(s, `{"action":"retry_blocked","tenant_id":7,"knowledge_base_id":"kb"}`, s.key); w.Code != 403 {
		t.Fatalf("read-only retry status=%d", w.Code)
	}
	if w := call(s, `{"action":"retry_blocked","tenant_id":7,"knowledge_base_id":"kb","can_write":true}`, s.key); w.Code != 200 || !strings.Contains(w.Body.String(), `"retried":0`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestGovernanceHealthSurfacesCatalogFailure(t *testing.T) {
	s := fixture(t).WithTagHealth(fakeTagHealth{err: errors.New("catalog unavailable")})
	w := call(s, `{"action":"governance_health","tenant_id":7,"knowledge_base_id":"kb"}`, s.key)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "tag_catalog_unavailable") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestGovernanceHealthScopesReconciliationProgress(t *testing.T) {
	var got []ingest.Scope
	s := fixture(t).WithReconciliationProgress(func(scope ingest.Scope) ingest.Progress {
		got = append(got, scope)
		return ingest.Progress{State: "retrying", Phase: "listing", LastSuccessAt: "2026-12-11T05:00:00Z", NextRetryAt: "2026-12-11T05:01:00Z"}
	})
	const request = `{"action":"governance_health","tenant_id":7,"knowledge_base_id":"kb"}`
	for _, r := range []string{
		strings.Replace(request, `"tenant_id":7`, `"tenant_id":8`, 1),
		strings.Replace(request, `"knowledge_base_id":"kb"`, `"knowledge_base_id":"other"`, 1),
	} {
		if w := call(s, r, s.key); w.Code != 403 || strings.Contains(w.Body.String(), "reconciliation") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if len(got) != 0 {
		t.Fatalf("unauthorized requests read status: %v", got)
	}
	w := call(s, request, s.key)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"reconciliation":{"state":"retrying","phase":"listing","last_success_at":"2026-12-11T05:00:00Z","next_retry_at":"2026-12-11T05:01:00Z"}`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(got) != 1 || got[0] != (ingest.Scope{TenantID: 7, KnowledgeBaseID: "kb"}) {
		t.Fatalf("wrong diagnostic scope: %v", got)
	}
}
