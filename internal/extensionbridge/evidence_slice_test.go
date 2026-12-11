package extensionbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestGlobalEvidenceRejectsUnselectedBeforeCallingHost(t *testing.T) {
	calls := 0
	mode := "valid"
	old := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = old })
	key := strings.Repeat("s", 32)
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", key)
	sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		var q sourceRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/bridge/check-evidence-slice" || r.Header.Get("Authorization") != "Bearer "+key || q.Scope != (SourceScope{7, "a"}) || q.Slice == nil || len(q.Slice.Inputs) != 1 || q.Handle != nil {
			t.Fatalf("wrong slice request")
		}
		out := EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"doc-a": "v1"}}
		switch mode {
		case "wrong-library":
			q.Scope.KnowledgeBaseID = "b"
		case "missing-version":
			delete(out.Versions, "doc-a")
		case "poisoned":
			out.Status = "applied"
			out.CorrectionContent = "foreign"
			out.AnnotationPolicy = "policy"
			out.CorrectionItems = []types.CorrectionReference{{ID: "c", Revision: 1, DocumentID: "doc-a", VersionID: "v2", ChunkID: "c1"}}
		}
		raw, _ := json.Marshal(map[string]any{"success": true, "request_id": q.RequestID, "scope": q.Scope, "data": out})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}

	target := func(kb, doc string) *types.SearchTarget {
		return &types.SearchTarget{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: kb, KnowledgeIDs: []string{doc}}
	}
	ctx, _ := BeginSourceRunForTargets(context.Background(), "user", "session", "attempt", types.SearchTargets{target("a", "doc-a"), target("b", "doc-b")})
	if calls != 0 {
		t.Fatal("selected but not yet hit KB started a check")
	}
	if !MultiKBEvidenceEnabled(ctx) {
		t.Fatal("missing per-KB context")
	}
	for _, kb := range []string{"c", "a"} {
		_, err := CheckEvidenceSlice(ctx, kb, []SourceInput{{DocumentID: "doc-b", ChunkID: "c1", Field: "content", ValueHash: SourceFieldHash("x")}}, "ask", "ask")
		if err == nil {
			t.Fatal("accepted document outside native grant")
		}
	}
	if calls != 0 {
		t.Fatal("unknown KB or unselected document contacted Host")
	}
	inputs := []SourceInput{{DocumentID: "doc-a", ChunkID: "c1", Field: "content", ValueHash: SourceFieldHash("x")}}
	for _, v := range []string{"valid", "wrong-library", "missing-version", "poisoned"} {
		mode = v
		out, e := CheckEvidenceSlice(ctx, "a", inputs, "query", "query")
		if (e == nil) != (v == "valid") || e != nil && len(out.Versions) != 0 {
			t.Fatalf("mode %s, accepted=%t", v, e == nil)
		}
	}
	for _, bad := range []*types.SearchTarget{
		{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a", ScopeTagIDs: []string{"selected"}},
		{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "a", KnowledgeIDs: []string{}},
		{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "a", KnowledgeIDs: []string{"doc-a"}, TagIDs: []string{"physical-filter"}},
	} {
		before := calls
		ctx, _ := BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", types.SearchTargets{bad, target("b", "doc-b")})
		if _, e := CheckEvidenceSlice(ctx, "a", inputs, "query", "query"); e == nil || calls != before {
			t.Fatal("restricted or empty target became whole library")
		}
	}
}

func TestSliceRequestSendsOnlyEffectiveNativeGrant(t *testing.T) {
	old := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = old })
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("a", 32))
	s := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a"}, {Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "b", KnowledgeIDs: []string{"parent", "not-selected"}}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 8, KnowledgeBaseID: "foreign"}}
	ctx, _ := BeginSourceRunForTargets(t.Context(), "user", "session", "attempt", s)
	ctx = WithRelatedDocumentFence(ctx, []string{"doc", "parent"})
	sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
		var q sourceRequest
		if e := json.NewDecoder(r.Body).Decode(&q); e != nil {
			t.Fatal(e)
		}
		gs := q.Slice.Grants
		if len(gs) != 2 || !relatedAllowed(gs, RelatedAnchor{KnowledgeBaseID: "a", DocumentID: "doc"}) || !relatedAllowed(gs, RelatedAnchor{KnowledgeBaseID: "b", DocumentID: "parent"}) || relatedAllowed(gs, RelatedAnchor{KnowledgeBaseID: "b", DocumentID: "not-selected"}) || relatedAllowed(gs, RelatedAnchor{KnowledgeBaseID: "foreign", DocumentID: "parent"}) || gs[0].Whole {
			t.Fatal("native scope expanded", gs)
		}
		raw, _ := json.Marshal(map[string]any{"success": true, "request_id": q.RequestID, "scope": q.Scope, "data": EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{"doc": "va"}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}
	if _, e := CheckEvidenceSlice(ctx, "a", []SourceInput{{DocumentID: "doc", ChunkID: "c", Field: "content", ValueHash: SourceFieldHash("fixture")}}, "invoices", "invoices"); e != nil {
		t.Fatal(e)
	}
}
