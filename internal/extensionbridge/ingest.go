package extensionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type ingestEvent struct {
	TenantID        uint64    `json:"tenant_id"`
	KnowledgeBaseID string    `json:"knowledge_base_id"`
	DocumentID      string    `json:"document_id"`
	SourceEventID   string    `json:"source_event_id"`
	Stage           string    `json:"stage"`
	Attempt         int       `json:"attempt"`
	ParseStatus     string    `json:"parse_status"`
	SourceUpdatedAt time.Time `json:"source_updated_at"`
}

type ingestDelivery struct {
	key   string
	event ingestEvent
}

var (
	ingestQueue   = make(chan ingestDelivery, 64)
	ingestStart   sync.Once
	ingestDropped atomic.Uint64
)

func IngestEventsEnabled() bool { return len(os.Getenv("AGENTRAG_INGEST_EVENT_KEY")) >= 32 }

// EmitIngestTerminal enqueues only an already committed native result. The
// Core queue is bounded and memory-only. Host reconciliation repairs current
// state if delivery fails or Core shuts down with entries still queued.
func EmitIngestTerminal(tenant uint64, kb, doc string, attempt int, status string, updatedAt time.Time) {
	key := os.Getenv("AGENTRAG_INGEST_EVENT_KEY")
	if len(key) < 32 || (status != "completed" && status != "failed") {
		return
	}
	if tenant == 0 || kb == "" || doc == "" || updatedAt.IsZero() || attempt < 0 {
		log.Print("bridge_ingest_event_missing_identity_reconcile")
		return
	}
	updatedAt = updatedAt.UTC()
	event := ingestEvent{TenantID: tenant, KnowledgeBaseID: kb, DocumentID: doc,
		SourceEventID: updatedAt.Format(time.RFC3339Nano), Stage: "terminal", Attempt: attempt,
		ParseStatus: status, SourceUpdatedAt: updatedAt}
	ingestStart.Do(func() {
		go func() {
			for delivery := range ingestQueue {
				if !sendIngestEvent(bridgeHTTPClient, delivery) {
					log.Print("bridge_ingest_event_delivery_failed_reconcile")
				}
				if lost := ingestDropped.Swap(0); lost != 0 {
					log.Printf("bridge_ingest_event_queue_full_reconcile count=%d", lost)
				}
			}
		}()
	})
	select {
	case ingestQueue <- ingestDelivery{key, event}:
	default:
		ingestDropped.Add(1)
	}
}

func sendIngestEvent(client *http.Client, delivery ingestDelivery) bool {
	body, err := json.Marshal(delivery.event)
	if err != nil || len(body) > maxRetrieveBytes {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8090/bridge/ingest-event", bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AgentRAG-Bridge-Version", "1")
	req.Header.Set("Authorization", "Bearer "+delivery.key)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-AgentRAG-Bridge-Version") != "1" {
		return false
	}
	var ack struct {
		Status string `json:"status"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
	return err == nil && len(data) <= 1024 && json.Unmarshal(data, &ack) == nil &&
		(ack.Status == "accepted" || ack.Status == "duplicate" || ack.Status == "stale")
}
