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

func TestCurrentSliceWireCoverage(t *testing.T) {
	t.Setenv("AGENTRAG_BEFORE_GENERATE_KEY", strings.Repeat("a", 32))
	previous := sourceHTTPClient
	t.Cleanup(func() { sourceHTTPClient = previous })
	for _, mode := range []string{"mixed", "current-only", "legacy", "undeclared", "overlap", "out-of-scope", "omitted-current", "no-usable"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
			ctx = withMultiKBEvidence(ctx, "u", "s", "attempt", types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "k"}})
			var inputs []SourceInput
			for _, id := range []string{"live", "fixed", "retired"} {
				for _, f := range []string{"content", "content_revision"} {
					inputs = append(inputs, SourceInput{DocumentID: id, ChunkID: id + "-c", Field: f, ValueHash: SourceFieldHash(id + f)})
				}
			}
			sourceHTTPClient = &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("X-LanRAG-Current-Evidence") != "1" {
					t.Fatal("missing current negotiation")
				}
				var request sourceRequest
				d := json.NewDecoder(r.Body)
				d.DisallowUnknownFields()
				if err := d.Decode(&request); err != nil {
					t.Fatal(err)
				}
				res := map[string]any{"status": "checked_no_match", "current_evidence": true, "versions": map[string]string{"fixed": "v1"}, "current_document_ids": []string{"live"}, "unavailable_document_ids": []string{"retired"}}
				switch mode {
				case "current-only":
					res["versions"] = map[string]string{}
					res["current_document_ids"] = []string{"live", "fixed"}
				case "legacy":
					delete(res, "current_evidence")
					delete(res, "current_document_ids")
					delete(res, "unavailable_document_ids")
					res["versions"] = map[string]string{"live": "v2", "fixed": "v1", "retired": "v3"}
				case "undeclared":
					delete(res, "current_evidence")
				case "overlap":
					res["current_document_ids"] = []string{"fixed", "live"}
				case "out-of-scope":
					res["unavailable_document_ids"] = []string{"foreign"}
				case "omitted-current":
					delete(res, "current_document_ids")
				case "no-usable":
					res["versions"] = map[string]string{}
					delete(res, "current_document_ids")
					res["unavailable_document_ids"] = []string{"live", "fixed", "retired"}
				}
				b, _ := json.Marshal(map[string]any{"success": true, "request_id": request.RequestID, "scope": request.Scope, "data": res})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
			})}
			out, err := CheckCurrentEvidenceSlice(ctx, "k", inputs, "question", "question")
			want := mode == "mixed" || mode == "current-only" || mode == "legacy"
			if (err == nil) != want {
				t.Fatalf("mode %s result=%#v err=%v", mode, out, err)
			}
			if mode == "mixed" && (len(out.FeedbackSources) != 1 || out.FeedbackSources[0].DocumentID != "fixed" || !out.CurrentEvidence) {
				t.Fatalf("unsafe feedback anchors: %#v", out)
			}
		})
	}
}
