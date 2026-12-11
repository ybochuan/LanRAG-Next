package extensionbridge

import (
	"context"
	"encoding/json"
	"github.com/Tencent/WeKnora/internal/types"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDiscoverCorrectionPinsIsExplicitScopedAndMetadataOnly(t *testing.T) {
	key := strings.Repeat("c", 32)
	t.Setenv("AGENTRAG_CORRECTION_SOURCES_KEY", key)
	var calls int
	mode, wantScope := "ok", "documents"
	old := bridgeHTTPClient
	t.Cleanup(func() { bridgeHTTPClient = old })
	body := "authorized chunk"
	bridgeHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if in["scope_mode"] != wantScope || in["lookup_version"] != float64(2) || r.Header.Get("Authorization") != "Bearer "+key || r.URL.Path != "/bridge/correction-sources" {
			t.Fatal("scope or negotiation lost")
		}
		pin := map[string]any{"document_id": "doc", "version_id": "v1", "chunk_id": "chunk", "content_hash": SourceHash([]byte(body)), "project_required": false}
		envelope := map[string]any{"lookup_version": 2, "tenant_id": 7, "knowledge_base_id": "kb", "partial": true, "pins": []any{pin}}
		switch mode {
		case "foreign document":
			pin["document_id"] = "else"
		case "foreign library":
			envelope["knowledge_base_id"] = "other"
		case "unexpected prose":
			pin["correction"] = "no"
		case "missing pin state":
			delete(pin, "project_required")
		case "duplicate":
			envelope["pins"] = []any{pin, pin}
		case "malformed digest":
			pin["content_hash"] = "bad"
		case "v1":
			envelope = map[string]any{"sources": []any{}}
		}
		raw, _ := json.Marshal(envelope)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}
	scoped := func(target *types.SearchTarget) context.Context {
		return withMultiKBEvidence(t.Context(), "user", "s", "a", types.SearchTargets{target})
	}
	doc := scoped(&types.SearchTarget{TenantID: 7, Type: types.SearchTargetTypeKnowledge, KnowledgeBaseID: "kb", KnowledgeIDs: []string{"doc"}})
	tag := scoped(&types.SearchTarget{TenantID: 7, Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb", TagIDs: []string{"tag"}})
	whole := scoped(&types.SearchTarget{TenantID: 7, Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb"})
	for _, ctx := range []context.Context{doc, tag, t.Context()} {
		if _, e := DiscoverWholeKBCorrectionPins(ctx, 7, "kb", "deadline", "deadline"); e == nil {
			t.Fatal("whole without native grant")
		}
	}
	if _, e := DiscoverWholeKBCorrectionPins(whole, 8, "kb", "deadline", "deadline"); e == nil {
		t.Fatal("wrong tenant")
	}
	if _, e := DiscoverCorrectionPins(doc, 7, "kb", []string{"else"}, "deadline", "deadline"); e == nil {
		t.Fatal("unknown document")
	}
	_, _ = DiscoverCorrectionPins(whole, 7, "kb", nil, "deadline", "deadline")
	if calls != 0 {
		t.Fatal("invalid/empty scope contacted Host")
	}
	for _, m := range []string{"foreign document", "foreign library", "unexpected prose", "missing pin state", "duplicate", "malformed digest", "v1", "ok"} {
		mode = m
		p, e := DiscoverCorrectionPins(doc, 7, "kb", []string{"doc"}, "deadline", "deadline")
		if mode != "ok" {
			if e == nil || len(p.Pins) != 0 {
				t.Fatal(m, "accepted invalid pins")
			}
			continue
		}
		if e != nil || !p.Partial || len(p.Pins) != 1 {
			t.Fatal("valid partial lost", e)
		}
		v := p.Pins[0]
		if !v.MatchesVerifiedSource("doc", "v1", "chunk", body) || v.MatchesVerifiedSource("doc", "v2", "chunk", body) || v.MatchesVerifiedSource("doc", "v1", "chunk", "other") || v.MatchesVerifiedSource("other", "v1", "chunk", body) {
			t.Fatal("pin allowed a source substitution")
		}
	}
	wantScope = "whole"
	if p, e := DiscoverWholeKBCorrectionPins(whole, 7, "kb", "deadline", "deadline"); e != nil || len(p.Pins) != 1 {
		t.Fatal("legitimate whole grant not used", e)
	}
}
