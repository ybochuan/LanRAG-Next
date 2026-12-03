package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// RecoverMissingLifecycleDirectory resumes only old lifecycle intents parked
// by the missing-tag precondition. Call after verifying the complete directory.
// The projector reads current truth again under the Writer before sending it.
func RecoverMissingLifecycleDirectory(ctx context.Context, db *store.DB, tenant uint64, kb string, now time.Time) error {
	names := managedLifecycleNames()
	reasons := make([]string, 0, len(names))
	states := make([]string, 0, len(names))
	for _, name := range names {
		reasons = append(reasons, "blocked: "+(&TagPreconditionError{Missing: []string{name}}).Error())
		states = append(states, name[len(stateNamespace):])
	}
	// These two slices contain only names from the frozen lifecycle dictionary.
	reasonJSON, _ := json.Marshal(reasons)
	stateJSON, _ := json.Marshal(states)
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ext_projection_outbox AS o
SET status='pending',next_retry_at=?,last_error='',processed_at=NULL
WHERE tenant_id=? AND knowledge_base_id=? AND status='dead' AND aggregate_type='document'
  AND projection_type='tag_projection' AND causation_type='lifecycle_event'
  AND last_error IN (SELECT value FROM json_each(?))
  AND EXISTS (
    SELECT 1 FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+`
    WHERE c.tenant_id=o.tenant_id AND c.knowledge_base_id=o.knowledge_base_id AND c.document_id=o.aggregate_id
      AND c.state IN (SELECT value FROM json_each(?)) AND `+store.LifecycleCurrentVerifiedSQL+`
  )`, now.UnixMilli(), strconv.FormatUint(tenant, 10), kb, string(reasonJSON), string(stateJSON))
		return err
	})
}
