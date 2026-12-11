package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

const observationBatchSize = 128

var errBatchChanged = errors.New("not all observations match the current source")

type observationBatchSink interface {
	ObserveBatch(context.Context, []Observation) error
}

// touchUnchanged refreshes only last_seen_at. All rows must match the current
// pointers inside the writer transaction; a single mismatch rolls back every
// touch so the caller can reuse the original ordered per-document path.
func (s *PersistentObserver) touchUnchanged(ctx context.Context, batch []Observation) error {
	if len(batch) < 2 || len(batch) > observationBatchSize {
		return errors.New("invalid observation batch size")
	}
	scope := batch[0].Scope
	type touch struct {
		DocumentID string `json:"doc"`
		Status     string `json:"status"`
		UpdatedAt  string `json:"updated_at"`
		SeenAt     int64  `json:"seen_at"`
	}
	touches := make([]touch, 0, len(batch))
	seen := make(map[string]bool, len(batch))
	for _, obs := range batch {
		if obs.Scope != scope || !validObservationScope(scope, obs.DocumentID) || seen[obs.DocumentID] ||
			strings.TrimSpace(obs.ParseStatus) == "" || obs.UpdatedAt.IsZero() || obs.ObservedAt.IsZero() || obs.Origin != "reconcile" {
			return errors.New("invalid reconcile observation batch")
		}
		seen[obs.DocumentID] = true
		touches = append(touches, touch{obs.DocumentID, obs.ParseStatus, obs.UpdatedAt.UTC().Format(time.RFC3339Nano), obs.ObservedAt.UnixMilli()})
	}
	payload, err := json.Marshal(touches)
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `WITH matched AS MATERIALIZED (
			SELECT p.rowid AS row_key,json_extract(j.value,'$.seen_at') AS seen_at
			FROM json_each(?) j CROSS JOIN ext_ingest_current p
			JOIN ext_ingest_observations o ON o.observation_id=p.last_observation_id
				AND o.tenant_id=p.tenant_id AND o.knowledge_base_id=p.knowledge_base_id AND o.document_id=p.document_id
			WHERE p.tenant_id=? AND p.knowledge_base_id=? AND p.document_id=json_extract(j.value,'$.doc')
				AND o.parse_status=json_extract(j.value,'$.status') AND o.source_updated_at=json_extract(j.value,'$.updated_at')
		)
		UPDATE ext_ingest_current AS c SET last_seen_at=MAX(c.last_seen_at,m.seen_at)
		FROM matched m WHERE c.rowid=m.row_key`, string(payload), strconv.FormatUint(scope.TenantID, 10), scope.KnowledgeBaseID)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != int64(len(batch)) {
			return errBatchChanged
		}
		return nil
	})
}

// ObserveBatch uses the fast path only for unchanged inputs. It always retries
// lifecycle decisions after the observation commit, including crash recovery.
func (o *LifecycleObserver) ObserveBatch(ctx context.Context, batch []Observation) error {
	if len(batch) == 0 {
		return nil
	}
	if len(batch) == 1 {
		return o.Observe(ctx, batch[0])
	}
	err := o.observations.touchUnchanged(ctx, batch)
	if errors.Is(err, errBatchChanged) {
		for _, obs := range batch {
			if err := o.Observe(ctx, obs); err != nil {
				return err
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	for _, obs := range batch {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := o.applyCompleted(ctx, obs); err != nil {
			return err
		}
	}
	return nil
}
