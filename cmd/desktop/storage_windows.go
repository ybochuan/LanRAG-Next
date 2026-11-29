package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	sqlitevec "github.com/asg017/sqlite-vec-go-bindings/cgo"
	"github.com/mattn/go-sqlite3"
	"golang.org/x/sys/windows"
)

const sharedStorageDir = "shared-storage"

func installedDatabase(profile string) (path string, shared bool, err error) {
	active := filepath.Join(profile, sharedStorageDir)
	if info, err := os.Lstat(active); err == nil {
		path := filepath.Join(active, "weknora.db")
		file, fileErr := os.Lstat(path)
		if !info.IsDir() || fileErr != nil || !file.Mode().IsRegular() || file.Size() == 0 {
			return "", false, errors.New("activated shared desktop database is missing or invalid")
		}
		return path, true, checkDesktopSQLite(profile)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	corePath := filepath.Join(profile, "weknora.db")
	legacyPath := filepath.Join(profile, "agentrag_ext.db")
	if info, err := os.Lstat(legacyPath); err == nil {
		if !info.Mode().IsRegular() {
			return "", false, errors.New("legacy extension database is not a regular file")
		}
		// A new profile that already used shared storage cannot silently
		// become separate if an older build created a legacy file beside it.
		if err := rejectAmbiguousDatabase(corePath); err != nil {
			return "", false, err
		}
		return corePath, false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(legacyPath + suffix); !errors.Is(err, os.ErrNotExist) {
			return "", false, errors.New("legacy extension database has sidecars but no main file")
		}
	}
	return corePath, true, checkDesktopSQLite(profile)
}

func checkDesktopSQLite(profile string) error {
	version, number, source := sqlite3.Version()
	if number < 3051003 || source == "" {
		return fmt.Errorf("shared desktop storage requires a WAL-reset-fixed SQLite build; Core links %s", version)
	}
	resolved, err := filepath.EvalSymlinks(profile)
	if err != nil {
		return err
	}
	volume := filepath.VolumeName(resolved)
	if len(volume) != 2 || volume[1] != ':' || windows.GetDriveType(windows.StringToUTF16Ptr(volume+`\`)) != windows.DRIVE_FIXED {
		return errors.New("shared desktop storage requires a local fixed Windows drive")
	}
	return nil
}

func openDesktopReadOnly(path string) (*sql.DB, error) {
	uriPath := filepath.ToSlash(path)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro&_busy_timeout=5000&_query_only=on"}
	sqlitevec.Auto()
	return sql.Open("sqlite3", u.String())
}

func rejectAmbiguousDatabase(path string) error {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	db, err := openDesktopReadOnly(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='ext_schema_migrations'").Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return errors.New("both a shared extension migration history and a separate extension database exist; desktop storage choice is ambiguous")
	}
	return nil
}

// The caller holds the same exclusive profile lock as a normally running
// desktop. Publication of the candidate directory changes the next startup.
func mergeInstalledDatabase(profile, hostBinary string) error {
	path, shared, err := installedDatabase(profile)
	if err != nil {
		return err
	}
	if shared {
		if filepath.Dir(path) == filepath.Join(profile, sharedStorageDir) {
			return nil
		}
		return errors.New("desktop profile has no separate extension database to merge")
	}
	if err := checkDesktopSQLite(profile); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(profile, ".shared-storage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	log, err := os.OpenFile(filepath.Join(profile, "storage-migration.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintln(log, time.Now().UTC().Format(time.RFC3339), "building shared database candidate")
	cmd := exec.Command(hostBinary, "-desktop-merge-profile", profile, "-desktop-merge-staging", staging)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		return errors.New("desktop database merge failed; see storage-migration.log")
	}
	if err := verifyDesktopCandidate(filepath.Join(staging, "weknora.db")); err != nil {
		fmt.Fprintln(log, err)
		return errors.New("desktop database verification failed; see storage-migration.log")
	}
	if err := os.Rename(staging, filepath.Join(profile, sharedStorageDir)); err != nil {
		return err
	}
	fmt.Fprintln(log, time.Now().UTC().Format(time.RFC3339), "shared database activated")
	return nil
}

func verifyDesktopCandidate(path string) error {
	db, err := openDesktopReadOnly(path)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return fmt.Errorf("Core integrity check failed: %w", err)
	}
	if integrity != "ok" {
		return errors.New("Core integrity check reported database errors")
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	if rows.Next() {
		rows.Close()
		return errors.New("candidate contains foreign key violations")
	}
	return errors.Join(rows.Err(), rows.Close())
}
