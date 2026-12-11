package review

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/outbox"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func TestSharedReviewSweepAllowsNullAndOverdueWithoutSchemaReadsOnWriter(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "weknora.db")
	core, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if _, err := core.ExecContext(ctx, `PRAGMA journal_mode=WAL;
		CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
		INSERT INTO schema_migrations VALUES(51);
		CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY);
		CREATE TABLE knowledges(id TEXT PRIMARY KEY);
		CREATE TABLE chunks(id TEXT PRIMARY KEY);`); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenSharedDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	s := NewService(db, func() time.Time { return now })
	scopes := []lifecycle.PolicyScope{{TenantID: 7, KnowledgeBaseID: "kb-a"}}

	if err := db.Write(ctx, func(tx *sql.Tx) error {
		for i := range 13 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO ext_document_annotations
				(tenant_id,knowledge_base_id,document_id,revision,review_due,labels_json)
				VALUES('7','kb-a',?,1,NULL,'{}')`, fmt.Sprintf("doc-%02d", i)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Sweep(ctx, scopes); err != nil {
		t.Fatalf("Shared sweep of NULL dates: %v", err)
	}
	if a, q := counts(t, db); a != 0 || q != 0 {
		t.Fatalf("NULL dates opened alerts=%d, outbox=%d", a, q)
	}

	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ext_document_annotations SET review_due=?
			WHERE tenant_id='7' AND knowledge_base_id='kb-a' AND document_id='doc-00'`, now.Add(-time.Hour).Format(time.RFC3339Nano))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Sweep(ctx, scopes); err != nil {
			t.Fatalf("Shared sweep of overdue date: %v", err)
		}
	}
	if a, q := counts(t, db); a != 1 || q != 1 {
		t.Fatalf("expected one alert and outbox item, got %d / %d", a, q)
	}
	alerts, err := s.List(ctx, outbox.Scope{TenantID: 7, KnowledgeBaseID: "kb-a"}, 20)
	if err != nil || len(alerts) != 1 || alerts[0].DocumentID != "doc-00" {
		t.Fatalf("unexpected read-side alert count=%d, err=%v", len(alerts), err)
	}
	item, err := outbox.NewStore(db).Claim(ctx, now, time.Minute)
	if err != nil || item == nil {
		t.Fatalf("claim Shared review alert: %v", err)
	}
	sent := 0
	handler := s.Handler(func(_ context.Context, a Alert) error {
		if a.DocumentID != "doc-00" {
			t.Fatalf("unexpected delivery: %q", a.DocumentID)
		}
		sent++
		return nil
	})
	for range 2 {
		if err := handler(ctx, *item); err != nil {
			t.Fatalf("Shared review delivery: %v", err)
		}
	}
	if sent != 1 {
		t.Fatalf("expected one delivery, got %d", sent)
	}
	// The fix must not broaden the Shared author's permission boundary.
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		var n int
		return tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&n)
	}); err == nil {
		t.Fatal("writer unexpectedly gained SQLite system-catalog access")
	}
}

func TestReviewScanFailurePhasesDoNotExposeRawValues(t *testing.T) {
	db, s, _, _ := fixture(t)
	ctx := t.Context()
	scopes := []lifecycle.PolicyScope{{TenantID: 7, KnowledgeBaseID: "kb-a"}}
	if phase := ScanFailurePhase(s.Sweep(ctx, nil)); phase != "scope" {
		t.Fatalf("invalid scope phase = %q", phase)
	}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ext_document_annotations
			(tenant_id,knowledge_base_id,document_id,revision,review_due,labels_json)
			VALUES('7','kb-a','doc-01',1,'synthetic-invalid-date','{}')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if phase := ScanFailurePhase(s.Sweep(ctx, scopes)); phase != "document_check" {
		t.Fatalf("invalid document phase = %q", phase)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if phase := ScanFailurePhase(s.Sweep(ctx, scopes)); phase != "candidate_read" {
		t.Fatalf("unavailable database phase = %q", phase)
	}
}
