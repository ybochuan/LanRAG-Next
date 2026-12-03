//go:build windows && cgo && sqlite_fts5

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"
)

// rehearseSharedSplit works only on test-owned copies. It leaves the shared
// database active so both domains can be compared after building the two files.
func rehearseSharedSplit(t *testing.T, ctx context.Context, shared *sql.DB, host string, nativeRows, extensionRows int) {
	t.Helper()
	dir := t.TempDir()
	nativePath := filepath.Join(dir, "weknora.db")
	extPath := filepath.Join(dir, "agentrag_ext.db")
	native, err := sql.Open("sqlite3", filepath.ToSlash(nativePath)+"?_foreign_keys=off")
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	native.SetMaxOpenConns(1)
	if err := backupCoreFixture(ctx, shared, native); err != nil {
		t.Fatal(err)
	}
	var expectedVersions int
	if err := shared.QueryRowContext(ctx, "SELECT count(*) FROM ext_schema_migrations").Scan(&expectedVersions); err != nil || expectedVersions == 0 {
		t.Fatalf("read source migration ledger: versions=%d: %v", expectedVersions, err)
	}
	cmd := sharedStoreCommand(ctx, host, nativePath, "export")
	cmd.Env = append(cmd.Env, "AGENTRAG_TEST_SPLIT_EXT_PATH="+extPath)
	if err := cmd.Run(); err != nil {
		t.Fatalf("export extension data from the shared snapshot: %v", err)
	}
	ext, err := openDesktopReadOnly(extPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ext.Close()
	var n, versions, foreignObjects int
	err = ext.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM ext_review_subjects),
		(SELECT count(*) FROM ext_schema_migrations WHERE length(checksum)=64),
		(SELECT count(*) FROM sqlite_schema WHERE tbl_name NOT GLOB 'ext_*' AND tbl_name NOT GLOB 'sqlite_*')`).
		Scan(&n, &versions, &foreignObjects)
	if err != nil || n != extensionRows || versions != expectedVersions || foreignObjects != 0 {
		t.Fatalf("split extension rows=%d versions=%d native objects=%d: %v", n, versions, foreignObjects, err)
	}
	if err := compareSplitLedgers(ctx, shared, ext); err != nil {
		t.Fatal(err)
	}
	rows, err := ext.QueryContext(ctx, `SELECT type,name FROM sqlite_schema WHERE tbl_name GLOB 'ext_*' AND type IN ('table','view') ORDER BY type DESC,name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tx, err := native.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// The extension export validated these objects against the published
	// migration catalog. Dropping tables also removes their indexes and triggers.
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			t.Fatal(err)
		}
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		if _, err := tx.ExecContext(ctx, "DROP "+kind+" main."+quoted); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var docs, fts, vectors, extObjects int
	err = native.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM knowledges),
		(SELECT count(*) FROM fixture_fts WHERE fixture_fts MATCH 'marker'),
		(SELECT count(*) FROM fixture_vec WHERE embedding MATCH '[1,0,0,0]' AND k=1),
		(SELECT count(*) FROM sqlite_schema WHERE tbl_name GLOB 'ext_*')`).Scan(&docs, &fts, &vectors, &extObjects)
	if err != nil || docs != nativeRows || fts != 1 || vectors != 1 || extObjects != 0 {
		t.Fatalf("split Core rows=%d FTS=%d vec0=%d extension objects=%d: %v", docs, fts, vectors, extObjects, err)
	}
	if err := verifyDesktopCandidate(nativePath); err != nil {
		t.Fatal(err)
	}
	if err := verifyDesktopCandidate(extPath); err != nil {
		t.Fatal(err)
	}
	err = shared.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM knowledges), (SELECT count(*) FROM ext_review_subjects)`).Scan(&docs, &n)
	if err != nil || docs != nativeRows || n != extensionRows {
		t.Fatalf("shared source altered during rehearsal: %d/%d %v", docs, n, err)
	}
	t.Logf("Split rehearsal preserved %d Core and %d Host rows, migration history, FTS5 and vec0", docs, n)
}

func compareSplitLedgers(ctx context.Context, shared, ext *sql.DB) error {
	query := "SELECT version, checksum FROM ext_schema_migrations ORDER BY version"
	source, err := shared.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer source.Close()
	export, err := ext.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer export.Close()
	for source.Next() {
		if !export.Next() {
			return errors.New("split extension ledger is incomplete")
		}
		var sourceVersion, exportVersion int
		var sourceChecksum, exportChecksum string
		if err := source.Scan(&sourceVersion, &sourceChecksum); err != nil {
			return err
		}
		if err := export.Scan(&exportVersion, &exportChecksum); err != nil {
			return err
		}
		if sourceVersion != exportVersion || sourceChecksum != exportChecksum {
			return fmt.Errorf("split extension ledger differs at version %d", sourceVersion)
		}
	}
	return errors.Join(source.Err(), export.Err())
}

func backupCoreFixture(ctx context.Context, source, destination *sql.DB) error {
	from, err := source.Conn(ctx)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := destination.Conn(ctx)
	if err != nil {
		return err
	}
	defer to.Close()
	return from.Raw(func(src any) error {
		return to.Raw(func(dst any) (err error) {
			backup, err := dst.(*sqlite3.SQLiteConn).Backup("main", src.(*sqlite3.SQLiteConn), "main")
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, backup.Finish()) }()
			done, err := backup.Step(-1)
			if err == nil && !done {
				return fmt.Errorf("Core fixture backup did not complete")
			}
			return err
		})
	})
}
