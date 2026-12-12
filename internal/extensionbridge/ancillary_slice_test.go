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

func TestNativeAncillaryNegotiationIsAtomicAndLegacyCompatible(t *testing.T) {
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("a", 32))
	old := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = old })
	ts := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "a"}, {Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "b"}}
	ctx, _ := BeginSourceRunForTargets(context.Background(), "u", "s", "at", ts)
	var ins []SourceInput
	for _, d := range []string{"primary", "child", "other"} {
		ins = append(ins, SourceInput{DocumentID: d, ChunkID: d + "-chunk", Field: "content", ValueHash: SourceFieldHash(d)})
	}
	for _, mode := range []string{"partial", "forms", "old-healthy", "old-missing", "all", "foreign", "overlap", "duplicate", "incomplete", "correction-on-omitted", "strict", "attachment-question", "explicit-file", "explicit-title", "chinese-annex"} {
		t.Run(mode, func(t *testing.T) {
			cctx := ctx
			orig := "Which policy?"
			if mode == "forms" {
				orig = "需要填写哪些附件表格？"
			}
			if mode == "attachment-question" {
				orig = "What does Appendix A say?"
			}
			if mode == "explicit-file" {
				cctx, _ = BeginSourceRunForTargets(context.Background(), "u", "s", "at", types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "a", KnowledgeIDs: []string{"primary", "other", "child"}}, ts[1]})
			}
			if mode == "explicit-title" {
				orig = "Read the Safety Form"
				cctx = WithNamedDocumentCheck(cctx, orig, orig, "safety form")
			}
			if mode == "chinese-annex" {
				orig = "\u9644\u4ef6\u4e00\u5982\u4f55\u586b\u5199"
			}
			calls := 0
			sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				var q sourceRequest
				dec := json.NewDecoder(r.Body)
				dec.DisallowUnknownFields()
				if dec.Decode(&q) != nil {
					t.Fatal("old Host could not decode request body")
				}
				if len(q.Slice.Inputs) != 3 {
					t.Fatal("downgrade retried with narrowed inputs")
				}
				if (r.Header.Get("X-AgentRAG-Parent-Checklist") == "1") != (mode == "forms") {
					t.Fatal("checklist negotiation")
				}
				enabled := r.Header.Get("X-AgentRAG-Allow-Ancillary-Omission") == "1"
				if enabled != (mode != "forms" && mode != "strict" && mode != "attachment-question" && mode != "explicit-file" && mode != "explicit-title" && mode != "chinese-annex") {
					t.Fatal("wrong opt-in", enabled)
				}
				res := map[string]any{"status": "checked_no_match", "versions": map[string]string{"primary": "vp", "other": "vo"}, "omitted_ancillary_document_ids": []string{"child"}}
				switch mode {
				case "old-healthy":
					res["versions"] = map[string]string{"primary": "vp", "other": "vo", "child": "vc"}
					delete(res, "omitted_ancillary_document_ids")
				case "old-missing":
					return &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(""))}, nil
				case "all":
					res["versions"] = map[string]string{}
					res["omitted_ancillary_document_ids"] = []string{"primary", "child", "other"}
				case "foreign":
					res["omitted_ancillary_document_ids"] = []string{"intruder"}
				case "overlap":
					res["omitted_ancillary_document_ids"] = []string{"primary"}
				case "duplicate":
					res["omitted_ancillary_document_ids"] = []string{"child", "child"}
				case "incomplete":
					res["versions"] = map[string]string{"other": "v"}
				case "correction-on-omitted":
					res["status"] = "applied"
					res["correction_items"] = []types.CorrectionReference{{ID: "fix", Revision: 1, DocumentID: "child", ChunkID: "child-chunk"}}
					res["correction_content"] = "bad"
					res["annotation_policy"] = "bad"
				}
				body, _ := json.Marshal(map[string]any{"success": true, "request_id": q.RequestID, "scope": q.Scope, "data": res})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}
			fn := CheckNativeEvidenceSlice
			if mode == "strict" {
				fn = CheckEvidenceSlice
			}
			cctx = context.WithValue(cctx, types.TenantIDContextKey, uint64(7))
			v, err := fn(cctx, "a", ins, orig, orig)
			accept := mode == "forms" || mode == "partial" || mode == "old-healthy"
			if calls != 1 || (err == nil) != accept {
				t.Fatal("mode, calls, err", mode, calls, err)
			}
			if mode == "partial" && (len(v.OmittedAncillaryDocumentIDs) != 1 || v.Versions["child"] != "") {
				t.Fatal("missing omit receipt")
			}
			if len(v.FeedbackSources) != len(v.Versions) {
				t.Fatal("only versioned bodies may produce feedback proof", v.FeedbackSources)
			}
			for _, a := range v.FeedbackSources {
				if a.VersionID == "" || a.VersionID != v.Versions[a.DocumentID] || a.TenantID != 7 || a.ContentHash != SourceFieldHash(a.DocumentID) {
					t.Fatal("invalid feedback proof", a)
				}
			}
		})
	}
}
