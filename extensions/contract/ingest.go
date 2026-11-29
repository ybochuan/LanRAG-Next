package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"
)

var ErrInvalidIngestEvent = errors.New("invalid ingest event")

// IngestEvent is the v1 notification for a committed native processing result.
// Attempt is zero-based and must be stable across delivery retries.
type IngestEvent struct {
	TenantID        uint64    `json:"tenant_id"`
	KnowledgeBaseID string    `json:"knowledge_base_id"`
	DocumentID      string    `json:"document_id"`
	SourceEventID   string    `json:"source_event_id"`
	Stage           string    `json:"stage"`
	Attempt         int       `json:"attempt"`
	ParseStatus     string    `json:"parse_status"`
	SourceUpdatedAt time.Time `json:"source_updated_at"`
}

func (e IngestEvent) Validate() error {
	if e.TenantID == 0 || !validID(e.KnowledgeBaseID) || !validID(e.DocumentID) || !validID(e.SourceEventID) ||
		e.Stage != "terminal" || e.Attempt < 0 || (e.ParseStatus != "completed" && e.ParseStatus != "failed") {
		return ErrInvalidIngestEvent
	}
	_, offset := e.SourceUpdatedAt.Zone()
	if offset != 0 || e.SourceUpdatedAt.IsZero() || e.SourceUpdatedAt.Year() < 1 || e.SourceUpdatedAt.Year() > 9999 {
		return ErrInvalidIngestEvent
	}
	return nil
}

// DecodeIngestEvent requires all eight fields and rejects duplicates, including
// duplicate attempt keys whose values could otherwise change the replay key.
func DecodeIngestEvent(data []byte) (IngestEvent, error) {
	var e IngestEvent
	if len(data) > MaxRequestBytes || !utf8.Valid(data) {
		return e, ErrInvalidIngestEvent
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if checkValue(d, 0) != nil {
		return e, ErrInvalidIngestEvent
	}
	if _, err := d.Token(); err != io.EOF {
		return e, ErrInvalidIngestEvent
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != 8 {
		return e, ErrInvalidIngestEvent
	}
	for key, value := range fields {
		switch key {
		case "tenant_id", "knowledge_base_id", "document_id", "source_event_id", "stage", "attempt", "parse_status", "source_updated_at":
		default:
			return e, ErrInvalidIngestEvent
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return e, ErrInvalidIngestEvent
		}
	}
	if json.Unmarshal(data, &e) != nil || e.Validate() != nil {
		return IngestEvent{}, ErrInvalidIngestEvent
	}
	return e, nil
}
