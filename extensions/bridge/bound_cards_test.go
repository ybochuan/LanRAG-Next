package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"net/http/httptest"
	"strings"
	"testing"
)

type boundPolicyFixture struct {
	attachmentPolicyFixture
	err error
}

func (f *boundPolicyFixture) BoundAttachmentCards(_ context.Context, tenant uint64, kb string, p map[string]string) (map[string][]contract.RelatedAttachment, error) {
	f.calls++
	if tenant != 7 || kb != "a" || p["p"] != "v" {
		return nil, errors.New("bad fixture")
	}
	return nil, f.err
}
func TestBoundAttachmentRouteContract(t *testing.T) {
	key := strings.Repeat("k", 32)
	for _, tc := range []struct {
		id   string
		err  error
		want int
	}{
		{"ok", nil, 200}, {"partial", retrieval.ErrIncompleteBoundCards, 200}, {"unavailable", errors.New("internal diagnostic"), 503}, {"no credential", nil, 401}, {"unknown field", nil, 400}, {"bad version", nil, 426},
	} {
		t.Run(tc.id, func(t *testing.T) {
			p := &boundPolicyFixture{err: tc.err}
			s := NewServerWithServices(Services{AfterRetrieve: &AttachmentHandler{Key: key, Policy: p}})
			body := `{"tenant_id":7,"request_id":"x","knowledge_base_id":"a","versions":{"p":"v"}}`
			if tc.id == "unknown field" {
				body = strings.Replace(body, "{", `{"whole_kb":true,`, 1)
			}
			r := httptest.NewRequest("POST", "/bridge/bound-attachment-cards", strings.NewReader(body))
			r.Header.Set(VersionHeader, Version)
			if tc.id == "bad version" {
				r.Header.Set(VersionHeader, "2")
			}
			if tc.id != "no credential" {
				r.Header.Set("Authorization", "Bearer "+key)
			}
			w := httptest.NewRecorder()
			s.Handler.ServeHTTP(w, r)
			if tc.id == "bad version" {
				if w.Code == 200 || p.calls != 0 {
					t.Fatal(w.Code, p.calls)
				}
				return
			}
			if w.Code != tc.want || strings.Contains(w.Body.String(), "internal diagnostic") {
				t.Fatal(w.Code, w.Body.String())
			}
			if w.Code == 200 {
				var got struct {
					Partial   bool   `json:"partial"`
					RequestID string `json:"request_id"`
				}
				if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.RequestID != "x" || got.Partial != (tc.id == "partial") {
					t.Fatal(w.Body.String())
				}
			}
		})
	}
}
