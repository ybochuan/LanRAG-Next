package extensionbridge

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestResolveTagScopeRejectsInvalidDecisions(t *testing.T) {
	key := strings.Repeat("k", 32)
	t.Setenv("AGENTRAG_MANAGEMENT_KEY", key)
	for _, tc := range []struct {
		name        string
		code        int
		allow, deny []string
		wantErr     error
	}{
		{"subset", 200, []string{"doc-2"}, []string{"doc-1"}, nil},
		{"unknown tag", 403, nil, nil, ErrIncompatibleTagScope},
		{"empty match", 200, []string{}, []string{"doc-1", "doc-2"}, ErrEmptyTagScope},
		{"foreign document", 200, []string{"other"}, []string{"doc-1"}, errInvalidDecision},
		{"host failure", 503, nil, nil, nil},
		{"host stopped", 0, nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct {
					RequestID string              `json:"request_id"`
					TenantID  uint64              `json:"tenant_id"`
					KBIDs     []string            `json:"knowledge_base_ids"`
					DocIDs    []string            `json:"knowledge_ids"`
					Tags      map[string][]string `json:"tag_scopes"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil ||
					r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-AgentRAG-Bridge-Version") != "1" ||
					payload.TenantID != 7 || !reflect.DeepEqual(payload.KBIDs, []string{"kb"}) ||
					!reflect.DeepEqual(payload.DocIDs, []string{"doc-1", "doc-2"}) ||
					!reflect.DeepEqual(payload.Tags, map[string][]string{"kb": {"old-tag"}}) {
					t.Error("tag lookup lost its native scope or credential")
				}
				w.WriteHeader(tc.code)
				if tc.code == 200 {
					_ = json.NewEncoder(w).Encode(Decision{RequestID: payload.RequestID, TenantID: 7,
						KnowledgeBaseIDs: []string{"kb"}, KnowledgeIDs: tc.allow, ExcludedDocumentIDs: tc.deny, DenyAll: len(tc.allow) == 0})
				}
			}))
			defer s.Close()
			routeContractTo(t, "/bridge/resolve-tag-scope", s.URL)
			if tc.code == 0 {
				s.Close()
			}
			ids, err := ResolveTagScope(t.Context(), 7, "kb", []string{"old-tag"}, []string{"doc-1", "doc-2"})
			if tc.name == "subset" {
				if err != nil || !reflect.DeepEqual(ids, tc.allow) {
					t.Fatalf("expected valid subset, got %v (%v)", ids, err)
				}
				return
			}
			if ids != nil || err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
				t.Fatalf("expected failure, got %v (%v)", ids, err)
			}
		})
	}
}
