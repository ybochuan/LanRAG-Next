package extensionbridge

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestIngestEventRequiresDurableVersionedACK(t *testing.T) {
	stamp := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	delivery := ingestDelivery{key: "test-ingest-key", event: ingestEvent{TenantID: 7, KnowledgeBaseID: "kb", DocumentID: "doc",
		SourceEventID: stamp.Format(time.RFC3339Nano), Stage: "terminal", Attempt: 3, ParseStatus: "completed", SourceUpdatedAt: stamp}}
	for _, tc := range []struct {
		name, version, body string
		code                int
		want                bool
	}{
		{"accepted", "1", `{"status":"accepted"}`, 200, true},
		{"duplicate", "1", `{"status":"duplicate"}`, 200, true},
		{"stale", "1", `{"status":"stale"}`, 200, true},
		{"unavailable", "1", `{"error":{"code":"ingest_event_unavailable"}}`, 503, false},
		{"wrong protocol", "2", `{"status":"accepted"}`, 200, false},
		{"ambiguous response", "1", `{"status":"ok"}`, 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &http.Client{Transport: provenanceRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.String() != "http://127.0.0.1:8090/bridge/ingest-event" ||
					r.Header.Get("X-AgentRAG-Bridge-Version") != "1" || r.Header.Get("Authorization") != "Bearer "+delivery.key {
					t.Error("wrong ingest route or credentials")
				}
				var actual ingestEvent
				if err := json.NewDecoder(r.Body).Decode(&actual); err != nil || actual != delivery.event {
					t.Errorf("ingest payload mismatch: %v", err)
				}
				if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 500*time.Millisecond {
					t.Error("ingest call missing 500ms deadline")
				}
				h := make(http.Header)
				h.Set("X-AgentRAG-Bridge-Version", tc.version)
				return &http.Response{StatusCode: tc.code, Header: h, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			if got := sendIngestEvent(c, delivery); got != tc.want {
				t.Fatalf("ACK=%t, want %t", got, tc.want)
			}
		})
	}
}
