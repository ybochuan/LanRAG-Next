package bridge

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/ingest"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func TestIngestEventDurableACK(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "ext.db")
	db, err := store.OpenDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	wake := make(chan struct{}, 1)
	key := strings.Repeat("k", 32)
	handler := &IngestHandler{Key: key, TenantID: 7, KnowledgeBaseIDs: []string{"kb"}, Events: ingest.NewEventStore(db), Reconcile: wake}
	server := NewServerWithServices(Services{IngestEvent: handler})
	body := `{"tenant_id":7,"knowledge_base_id":"kb","document_id":"doc","source_event_id":"terminal-1","stage":"terminal","attempt":0,"parse_status":"completed","source_updated_at":"2026-11-29T00:00:00.1Z"}`
	post := func(payload, credential, version string, wantCode int, wantBody string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/bridge/ingest-event", strings.NewReader(payload))
		r.Header.Set(VersionHeader, version)
		r.Header.Set("Authorization", "Bearer "+credential)
		w := httptest.NewRecorder()
		server.Handler.ServeHTTP(w, r)
		if w.Code != wantCode || !strings.Contains(w.Body.String(), wantBody) || w.Header().Get(VersionHeader) != Version {
			t.Fatalf("HTTP %d %q, want %d %s", w.Code, w.Body.String(), wantCode, wantBody)
		}
	}
	post(body, key, "2", 400, "unsupported_bridge_version")
	post(body, "other", Version, 401, "ingest_event_unauthorized")
	post(strings.Replace(body, `"tenant_id":7`, `"tenant_id":8`, 1), key, Version, 403, "ingest_scope_not_configured")
	post(strings.Replace(body, `"kb"`, `"other"`, 1), key, Version, 403, "ingest_scope_not_configured")
	post(strings.Replace(body, `"attempt":0`, `"attempt":1,"attempt":0`, 1), key, Version, 400, "invalid_ingest_event")
	post(strings.Replace(body, `"stage":"terminal"`, `"stage":"index"`, 1), key, Version, 400, "invalid_ingest_event")
	post(strings.Repeat(" ", 1<<20)+body, key, Version, 413, "ingest_event_too_large")
	ddl := func(statement string) {
		t.Helper()
		if err := db.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, statement)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	ddl(`CREATE TRIGGER ext_reject_ingest AFTER INSERT ON ext_ingest_events BEGIN SELECT RAISE(ABORT,'fixture'); END`)
	post(body, key, Version, 503, "ingest_event_unavailable")
	if len(wake) != 0 {
		t.Fatal("failed transaction woke reconciliation")
	}
	ddl(`DROP TRIGGER ext_reject_ingest`)
	post(body, key, Version, 200, `"status":"accepted"`)
	select {
	case <-wake:
	default:
		t.Fatal("committed new event did not wake reconciliation")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.OpenDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	handler.Events = ingest.NewEventStore(db)
	post(body, key, Version, 200, `"status":"duplicate"`)
	failed := strings.Replace(body, "completed", "failed", 1)
	post(failed, key, Version, 409, "ingest_event_conflict")
	otherFailed := strings.Replace(failed, "terminal-1", "terminal-2", 1)
	post(otherFailed, key, Version, 409, "ingest_event_conflict")
	// A whole second is earlier than its fractional form even though their wire strings sort differently.
	post(strings.Replace(otherFailed, "00.1Z", "00Z", 1), key, Version, 200, `"status":"stale"`)
	scope := ingest.Scope{TenantID: 7, KnowledgeBaseID: "kb"}
	later := time.Date(2026, 11, 29, 0, 0, 2, 0, time.UTC)
	if err := ingest.NewObserver(db).Observe(ctx, ingest.Observation{
		Snapshot: ingest.Snapshot{Scope: scope, DocumentID: "doc", ParseStatus: "processing", UpdatedAt: later},
		Origin:   "reconcile", ObservedAt: later,
	}); err != nil {
		t.Fatal(err)
	}
	post(strings.Replace(strings.Replace(body, "terminal-1", "terminal-3", 1), "00.1Z", "01Z", 1), key, Version, 200, `"status":"stale"`)
	if len(wake) != 0 {
		t.Fatal("stale or duplicate event woke reconciliation")
	}
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var accepted, stale, lifecycle, outbox int
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM ext_ingest_events WHERE disposition='accepted'),
			(SELECT COUNT(*) FROM ext_ingest_events WHERE disposition='stale'),
			(SELECT COUNT(*) FROM ext_lifecycle_events),(SELECT COUNT(*) FROM ext_projection_outbox)`).Scan(&accepted, &stale, &lifecycle, &outbox); err != nil {
			return err
		}
		if accepted != 1 || stale != 2 || lifecycle != 0 || outbox != 0 {
			t.Errorf("unexpected durable counts %d %d %d %d", accepted, stale, lifecycle, outbox)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
