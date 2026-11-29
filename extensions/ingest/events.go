package ingest

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// Fixed precision keeps SQLite text ordering equal to UTC time ordering.
const eventTimeLayout = "2006-01-02T15:04:05.000000000Z"

const (
	EventAccepted  = "accepted"
	EventDuplicate = "duplicate"
	EventStale     = "stale"
)

var ErrEventConflict = errors.New("conflicting ingest event")

// EventStore journals original pipeline events. Reconciliation independently
// verifies native state before the lifecycle machine can change governance.
type EventStore struct{ db *store.DB }

func NewEventStore(db *store.DB) *EventStore { return &EventStore{db} }

// Record returns a disposition only after the write transaction commits.
func (s *EventStore) Record(ctx context.Context, e contract.IngestEvent) (string, error) {
	if err := e.Validate(); err != nil {
		return "", err
	}
	scope := Scope{TenantID: e.TenantID, KnowledgeBaseID: e.KnowledgeBaseID}
	args := observationArgs(scope, e.DocumentID)
	key := append(args, e.SourceEventID, e.Stage, e.Attempt)
	updated := e.SourceUpdatedAt.UTC().Format(eventTimeLayout)
	var disposition string
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		var status, stamp string
		err := tx.QueryRowContext(ctx, `SELECT parse_status,source_updated_at FROM ext_ingest_events
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id=? AND source_event_id=? AND stage=? AND attempt=?`, key...).Scan(&status, &stamp)
		switch {
		case err == nil:
			if status != e.ParseStatus || stamp != updated {
				return ErrEventConflict
			}
			disposition = EventDuplicate
			return nil
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}

		disposition = EventAccepted
		compare := func(parseStatus, sourceUpdatedAt string) error {
			if updated == sourceUpdatedAt && e.ParseStatus != parseStatus {
				return ErrEventConflict
			}
			if updated < sourceUpdatedAt {
				disposition = EventStale
			}
			return nil
		}
		err = tx.QueryRowContext(ctx, `SELECT parse_status,source_updated_at FROM ext_ingest_events
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id=? AND disposition='accepted'
			ORDER BY source_updated_at DESC LIMIT 1`, args...).Scan(&status, &stamp)
		switch {
		case err == nil:
			if err := compare(status, stamp); err != nil {
				return err
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		current, err := readObservation(tx.QueryRowContext(ctx, currentQuery, args...), scope, e.DocumentID)
		switch {
		case err == nil:
			if err := compare(current.ParseStatus, current.UpdatedAt.UTC().Format(eventTimeLayout)); err != nil {
				return err
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO ext_ingest_events(tenant_id,knowledge_base_id,document_id,
			source_event_id,stage,attempt,parse_status,source_updated_at,received_at,disposition) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			append(key, e.ParseStatus, updated, time.Now().UTC().UnixMilli(), disposition)...)
		return err
	})
	if err != nil {
		return "", err
	}
	return disposition, nil
}
