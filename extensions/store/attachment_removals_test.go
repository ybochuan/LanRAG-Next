package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func insertRemovalFixture(ctx context.Context, db *DB, tenant, kb, parent, attachmentID, parentHash, sha string, detached, removed any) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ext_attachment_links(
			import_id, tenant_id, knowledge_base_id, parent_document_id, parent_file_hash, attachment_sha256,
			attachment_file_hash, attachment_id, submitted, created_at, detached_at, removed_at)
			VALUES(?,?,?,?,?,?,?,?,1,'2026-12-11',?,?)`, parent+"-"+attachmentID+"-"+tenant+"-"+kb,
			tenant, kb, parent, parentHash, sha, strings.Repeat("f", 32), attachmentID, detached, removed)
		return err
	})
}

func TestAttachmentRemovalFingerprintsMatchExactScopedVersions(t *testing.T) {
	ctx := t.Context()
	db, err := OpenDurable(ctx, filepath.Join(t.TempDir(), "ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := "2026-12-11"
	current, old := strings.Repeat("a", 32), strings.Repeat("b", 32)
	hash := func(s string) string { return strings.Repeat(s, 64) }
	for _, tc := range []struct {
		tenant, kb, parent, child, parentHash, hash string
		detached, removed                           any
	}{
		{"7", "kb", "parent-a", "detached-a", current, hash("1"), now, nil},
		{"7", "kb", "parent-a", "old-a", old, hash("2"), nil, now},
		{"7", "kb", "parent-a", "queued-a", current, hash("3"), nil, nil},
		{"7", "kb", "parent-a", "active-a", current, hash("4"), nil, nil},
		{"7", "kb", "parent-z", "removed-z", old, hash("1"), nil, now},
		{"7", "other-kb", "parent-a", "other-kb-child", current, hash("5"), now, nil},
		{"8", "kb", "parent-a", "other-tenant-child", current, hash("6"), nil, now},
	} {
		if err := insertRemovalFixture(ctx, db, tc.tenant, tc.kb, tc.parent, tc.child, tc.parentHash, tc.hash, tc.detached, tc.removed); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO ext_attachment_delete_intents(tenant_id,knowledge_base_id,document_id,created_at) VALUES('7','kb','queued-a',?)", now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{"parent-a": current, "parent-z": old, "absent": current}
	got, err := db.AttachmentRemovalFingerprints(ctx, 7, "kb", versions)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got["parent-a"]) != 2 || !got["parent-a"][hash("1")] || !got["parent-a"][hash("3")] ||
		len(got["parent-z"]) != 1 || !got["parent-z"][hash("1")] {
		t.Fatalf("unexpected scoped removals: %+v", got)
	}
	for parent, version := range versions {
		legacy, err := db.AttachmentImportState(ctx, 7, "kb", parent, version)
		if err != nil {
			t.Fatal(err)
		}
		for sha, state := range legacy {
			if (state == "removed") != got[parent][sha] {
				t.Fatalf("removal result for %s %s diverged from legacy state %s", parent, sha, state)
			}
		}
	}
}

func BenchmarkAttachmentRemovalRead(b *testing.B) {
	db, err := OpenDurable(b.Context(), filepath.Join(b.TempDir(), "ext.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	const count, batchSize = 512, 128
	parents := make([]string, count)
	version, sha := strings.Repeat("a", 32), strings.Repeat("b", 64)
	batches := make([]map[string]string, count/batchSize)
	for i := range batches {
		batches[i] = map[string]string{}
	}
	for i := range parents {
		parents[i] = fmt.Sprintf("parent-%04d", i)
		batches[i/batchSize][parents[i]] = version
		var detached any
		if i%2 == 0 {
			detached = "2026-12-11"
		}
		if err := insertRemovalFixture(b.Context(), db, "7", "kb", parents[i], fmt.Sprintf("child-%04d", i), version, sha, detached, nil); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("legacy", func(b *testing.B) {
		for b.Loop() {
			n := 0
			for _, parent := range parents {
				states, err := db.AttachmentImportState(b.Context(), 7, "kb", parent, version)
				if err != nil {
					b.Fatal(err)
				}
				if states[sha] == "removed" {
					n++
				}
			}
			if n != count/2 {
				b.Fatalf("removed = %d", n)
			}
		}
		b.ReportMetric(count, "queries/op")
	})
	b.Run("batched", func(b *testing.B) {
		for b.Loop() {
			n := 0
			for _, versions := range batches {
				states, err := db.AttachmentRemovalFingerprints(b.Context(), 7, "kb", versions)
				if err != nil {
					b.Fatal(err)
				}
				for _, removed := range states {
					if removed[sha] {
						n++
					}
				}
			}
			if n != count/2 {
				b.Fatalf("removed = %d", n)
			}
		}
		b.ReportMetric(count/batchSize, "queries/op")
	})
}
