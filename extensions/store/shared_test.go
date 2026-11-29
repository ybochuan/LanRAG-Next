package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func createSharedFixture(t *testing.T, path string) *sql.DB {
	t.Helper()
	core, err := sql.Open("sqlite", dataSource(path, false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { core.Close() })
	_, err = core.Exec(`
		CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
		INSERT INTO schema_migrations VALUES(51);
		CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY);
		CREATE TABLE knowledges(id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT);
		CREATE TABLE chunks(id TEXT PRIMARY KEY);
		INSERT INTO knowledges(title) VALUES('native record');`)
	if err != nil {
		t.Fatal(err)
	}
	return core
}

func TestSharedStoreKeepsWritesInExtensionDomain(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "weknora.db")
	if _, err := OpenSharedDurable(ctx, path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing Core file: %v", err)
	}
	core := createSharedFixture(t, path)
	db, err := OpenSharedDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO ext_review_subjects SELECT '7','kb',value FROM json_each('[\"doc\"]')")
		return err
	}); err != nil {
		t.Fatalf("extension JSON write: %v", err)
	}
	for _, query := range []string{
		"UPDATE knowledges SET title='modified'",
		"DROP TABLE knowledges",
		"CREATE TRIGGER ext_unsafe AFTER INSERT ON ext_review_subjects BEGIN DELETE FROM knowledges; END",
		"PRAGMA foreign_keys=OFF",
	} {
		if err := db.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(query); return err }); err == nil {
			t.Fatalf("shared writer allowed %q", query)
		}
	}
	if err := db.ViewNative(ctx, path, func(tx *sql.Tx) error {
		var n int
		err := tx.QueryRow("SELECT count(*) FROM " + db.NativeSchema() + ".knowledges, ext_review_subjects WHERE title='native record' AND document_id='doc'").Scan(&n)
		if err != nil || n != 1 {
			t.Fatalf("shared read found %d rows: %v", n, err)
		}
		if _, err := tx.Exec("DELETE FROM ext_review_subjects"); err == nil {
			t.Fatal("shared native view accepted an extension write")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.ViewNative(ctx, filepath.Join(t.TempDir(), "different.db"), func(*sql.Tx) error { return nil }); err == nil {
		t.Fatal("shared read accepted another file")
	}
	var n int
	if err := core.QueryRow("SELECT count(*) FROM ext_schema_migrations").Scan(&n); err != nil || n != LatestSchemaVersion {
		t.Fatalf("Core did not observe extension history: %d, %v", n, err)
	}
}

func TestDesktopMergePreservesOriginsAndExtensionIdentity(t *testing.T) {
	ctx := context.Background()
	profile, staging := t.TempDir(), t.TempDir()
	nativePath := filepath.Join(profile, "weknora.db")
	core := createSharedFixture(t, nativePath)
	for _, version := range []int{1, 2, 3, 4, 5, 7} {
		if _, err := core.Exec(migrationSQL(version)); err != nil {
			t.Fatal(err)
		}
	}
	legacyPath := filepath.Join(profile, "agentrag_ext.db")
	legacy, err := OpenDurable(ctx, legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if err := legacy.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			INSERT INTO ext_review_subjects(rowid,tenant_id,knowledge_base_id,document_id) VALUES(12,'7','kb','document');
			INSERT INTO sqlite_sequence(name,seq) VALUES('ext_lifecycle_events',75);
			ALTER TABLE ext_schema_migrations DROP COLUMN checksum;
		`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	beforeNative, err := os.ReadFile(nativePath)
	if err != nil {
		t.Fatal(err)
	}
	beforeLegacy, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := MergeDesktopDB(ctx, profile, staging); err != nil {
		t.Fatal(err)
	}
	for path, expected := range map[string][]byte{nativePath: beforeNative, legacyPath: beforeLegacy} {
		actual, err := os.ReadFile(path)
		if err != nil || string(actual) != string(expected) {
			t.Fatalf("original database changed: %s: %v", filepath.Base(path), err)
		}
	}
	candidate := filepath.Join(staging, "weknora.db")
	db, err := OpenSharedDurable(ctx, candidate)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ViewNative(ctx, candidate, func(tx *sql.Tx) error {
		var rowID, nativeSeq, extSeq, versions int
		err := tx.QueryRow(`SELECT
			(SELECT rowid FROM ext_review_subjects WHERE document_id='document'),
			(SELECT seq FROM sqlite_sequence WHERE name='knowledges'),
			(SELECT seq FROM sqlite_sequence WHERE name='ext_lifecycle_events'),
			(SELECT count(*) FROM ext_schema_migrations WHERE length(checksum)=64)`).Scan(&rowID, &nativeSeq, &extSeq, &versions)
		if err == nil && (rowID != 12 || nativeSeq != 1 || extSeq != 75 || versions != LatestSchemaVersion) {
			t.Fatalf("candidate identity or history changed: %d %d %d %d", rowID, nativeSeq, extSeq, versions)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopMergeRejectsAmbiguousNativeData(t *testing.T) {
	profile, staging := t.TempDir(), t.TempDir()
	core := createSharedFixture(t, filepath.Join(profile, "weknora.db"))
	for _, version := range []int{1, 2, 3, 4, 5, 7} {
		if _, err := core.Exec(migrationSQL(version)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := core.Exec("INSERT INTO ext_lifecycle_rules VALUES('7','kb',1,'{}')"); err != nil {
		t.Fatal(err)
	}
	legacy, err := OpenDurable(t.Context(), filepath.Join(profile, "agentrag_ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := MergeDesktopDB(t.Context(), profile, staging); err == nil {
		t.Fatal("merged a Core snapshot with competing extension data")
	}
	var count int
	if err := core.QueryRow("SELECT count(*) FROM ext_lifecycle_rules").Scan(&count); err != nil || count != 1 {
		t.Fatalf("Core snapshot source was changed: %d %v", count, err)
	}
}

// TestSharedStoreProcess is invoked by the Windows Core-driver integration
// test as a second process linked with Host's SQLite implementation.
func TestSharedStoreProcess(t *testing.T) {
	role := os.Getenv("AGENTRAG_TEST_SHARED_ROLE")
	if role == "" {
		t.Skip("Windows shared SQLite process fixture")
	}
	path := os.Getenv("AGENTRAG_TEST_SHARED_PATH")
	if role == "export" {
		to := os.Getenv("AGENTRAG_TEST_SPLIT_EXT_PATH")
		if !filepath.IsAbs(to) {
			t.Fatal("split fixture requires a destination")
		}
		file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		writer, conn, err := reserveWriter(t.Context(), "sqlite", existingWriterSource(to, true))
		if err != nil {
			t.Fatal(err)
		}
		copyErr := copyExtensionDomain(t.Context(), conn, path, true)
		if err := errors.Join(copyErr, conn.Close(), writer.Close()); err != nil {
			t.Fatal(err)
		}
		separate, err := OpenDurable(t.Context(), to)
		if err != nil {
			t.Fatal(err)
		}
		if err := separate.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	if role == "legacy" {
		db, err := OpenDurable(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	db, err := OpenSharedDurable(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fmt.Println("shared-writer-ready")
	var writes int
	var delay string
	if _, err := fmt.Fscan(os.Stdin, &writes, &delay); err != nil {
		t.Fatal(err)
	}
	interval, err := time.ParseDuration(delay)
	if err != nil || interval < 0 || writes <= 0 {
		t.Fatalf("invalid shared writer workload: %d %q", writes, delay)
	}
	fmt.Println("shared-writer-starting")
	for i := range writes {
		if interval > 0 {
			time.Sleep(interval)
		}
		err := db.Write(t.Context(), func(tx *sql.Tx) error {
			id := fmt.Sprintf("doc-%d", i)
			if role == "crash" {
				id = "uncommitted"
			}
			if _, err := tx.Exec("INSERT INTO ext_review_subjects VALUES('7','kb',?)", id); err != nil {
				return err
			}
			if role == "crash" {
				fmt.Println("shared-write-uncommitted")
				_, err := io.Copy(io.Discard, os.Stdin)
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
