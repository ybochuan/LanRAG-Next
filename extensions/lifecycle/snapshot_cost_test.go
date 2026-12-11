package lifecycle

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func BenchmarkLifecycleSnapshotCost(b *testing.B) {
	ctx := b.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(b.TempDir(), "snapshot.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { db.Close() })
	s := Scope{7, "kb-a", "doc-a"}
	m := NewMachine(db, time.Now)
	if _, err := NewStore(db).Append(ctx, Event{EventID: "init", TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "doc-a", ToState: Pending, Reason: "fixture", OccurredAt: time.Now()}); err != nil {
		b.Fatal(err)
	}
	type read func(context.Context, *sql.Tx) error
	for _, tc := range []struct {
		name string
		f    read
	}{
		{"transaction_only", func(context.Context, *sql.Tx) error { return nil }},
		{"current", func(ctx context.Context, tx *sql.Tx) error {
			_, _, e := store.ReadLifecycleCurrentTx(ctx, tx, s.TenantID, s.KnowledgeBaseID, s.DocumentID)
			return e
		}},
		{"annotations", func(ctx context.Context, tx *sql.Tx) error {
			_, _, _, e := attachmentAnnotationsTx(ctx, tx, s)
			return e
		}},
		{"policy", func(ctx context.Context, tx *sql.Tx) error {
			_, e := resolveRulesTx(ctx, tx, PolicyScope{s.TenantID, s.KnowledgeBaseID})
			return e
		}},
		{"unconfigured_dependencies", func(ctx context.Context, tx *sql.Tx) error {
			_, e := dependencies.LoadTx(ctx, tx, dependencies.Scope{TenantID: s.TenantID, KnowledgeBaseID: s.KnowledgeBaseID, DocumentID: s.DocumentID})
			return e
		}},
		{"full", func(ctx context.Context, _ *sql.Tx) error { _, e := m.Snapshot(ctx, s); return e }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var err error
				if tc.name == "full" {
					err = tc.f(ctx, nil)
				} else {
					err = db.View(ctx, func(tx *sql.Tx) error { return tc.f(ctx, tx) })
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
