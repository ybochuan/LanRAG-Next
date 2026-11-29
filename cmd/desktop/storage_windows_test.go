//go:build windows && cgo && sqlite_fts5

package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sqlitevec "github.com/asg017/sqlite-vec-go-bindings/cgo"
	"golang.org/x/sys/windows"
)

func TestDesktopSharedWAL(t *testing.T) {
	host := os.Getenv("LANRAG_TEST_SHARED_STORE_EXE")
	hostBinary := os.Getenv("LANRAG_TEST_SHARED_HOST_EXE")
	if host == "" || hostBinary == "" {
		t.Skip("set LANRAG_TEST_SHARED_STORE_EXE and LANRAG_TEST_SHARED_HOST_EXE")
	}
	writes, interval := 40, time.Duration(0)
	timeout := time.Minute
	if os.Getenv("LANRAG_TEST_SHARED_SOAK") == "1" {
		writes, interval = 1200, 150*time.Millisecond
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	profile := filepath.Join(cache, "LanRAG Lite")
	if err := os.MkdirAll(profile, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "weknora.db")
	sqlitevec.Auto()
	core, err := sql.Open("sqlite3", filepath.ToSlash(path)+"?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	core.SetMaxOpenConns(1)
	_, err = core.ExecContext(ctx, `
		CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,dirty INTEGER);
		INSERT INTO schema_migrations VALUES(51,0);
		CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY);
		CREATE TABLE knowledges(id INTEGER PRIMARY KEY, title TEXT);
		CREATE TABLE chunks(id TEXT PRIMARY KEY);
		CREATE VIRTUAL TABLE fixture_fts USING fts5(content);
		CREATE VIRTUAL TABLE fixture_vec USING vec0(embedding float[4]);
		INSERT INTO fixture_fts VALUES('native index marker');
		INSERT INTO fixture_vec(rowid,embedding) VALUES(1,'[1,0,0,0]');`)
	if err != nil {
		t.Fatal(err)
	}
	var version, source, journal string
	var sync, busy, fk, checkpoint int
	err = core.QueryRowContext(ctx, `SELECT sqlite_version(),sqlite_source_id(),
		(SELECT journal_mode FROM pragma_journal_mode),
		(SELECT synchronous FROM pragma_synchronous),
		(SELECT timeout FROM pragma_busy_timeout),
		(SELECT foreign_keys FROM pragma_foreign_keys)`).Scan(&version, &source, &journal, &sync, &busy, &fk)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.QueryRowContext(ctx, "PRAGMA wal_autocheckpoint").Scan(&checkpoint); err != nil {
		t.Fatal(err)
	}
	t.Logf("Core SQLite %s (%s), journal=%s sync=%d busy=%d fk=%d autocheckpoint=%d", version, source, journal, sync, busy, fk, checkpoint)
	if journal != "wal" || sync != 1 || busy != 5000 || fk != 1 || checkpoint != 1000 {
		t.Fatal("unexpected Core connection settings")
	}
	if err := checkDesktopSQLite(profile); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(profile, "agentrag_ext.db")
	if err := sharedStoreCommand(ctx, host, legacyPath, "legacy").Run(); err != nil {
		t.Fatal(err)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	originalPath := path
	selected, shared, err := installedDatabase(profile)
	if err != nil || shared || selected != originalPath {
		t.Fatalf("legacy profile selected %q shared=%t: %v", selected, shared, err)
	}
	installed := prepareMigrationFixture(t, hostBinary)
	lockPath, err := windows.UTF16PtrFromString(filepath.Join(profile, "desktop.lock"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := windows.CreateFile(lockPath, windows.GENERIC_READ, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, lockedErr := prepareInstalledDesktop(installed)
	closeErr := windows.CloseHandle(lock)
	if lockedErr == nil || errors.Is(lockedErr, errDesktopStoragePrepared) || closeErr != nil {
		t.Fatalf("maintenance did not respect the desktop profile lock: %v / %v", lockedErr, closeErr)
	}
	if _, err := prepareInstalledDesktop(installed); !errors.Is(err, errDesktopStoragePrepared) {
		log, _ := os.ReadFile(filepath.Join(profile, "storage-migration.log"))
		t.Log(string(log))
		t.Fatalf("installed desktop maintenance did not complete: %v", err)
	}
	path, shared, err = installedDatabase(profile)
	if err != nil || !shared || path != filepath.Join(profile, sharedStorageDir, "weknora.db") {
		t.Fatalf("migrated profile selected %q shared=%t: %v", path, shared, err)
	}
	if _, err := prepareInstalledDesktop(installed); !errors.Is(err, errDesktopStoragePrepared) {
		t.Fatalf("retrying an activated migration: %v", err)
	}
	for _, original := range []string{originalPath, legacyPath} {
		if _, err := os.Stat(original); err != nil {
			t.Fatalf("migration removed original database: %v", err)
		}
	}
	core, err = sql.Open("sqlite3", filepath.ToSlash(path)+"?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	core.SetMaxOpenConns(1)
	var fts, vec int
	if err := core.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM fixture_fts WHERE fixture_fts MATCH 'marker'),
		(SELECT count(*) FROM fixture_vec WHERE embedding MATCH '[1,0,0,0]' AND k=1)`).Scan(&fts, &vec); err != nil || fts != 1 || vec != 1 {
		t.Fatalf("FTS5/vec0 on merged database: %d/%d, %v", fts, vec, err)
	}

	writer, input, output := startSharedStoreProcess(t, ctx, host, path, "write")
	waitSharedStoreLine(t, output, "shared-writer-ready")
	hold, err := core.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	if _, err := hold.Exec("INSERT INTO knowledges VALUES(0,'holds writer lock')"); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(input, writes, interval); err != nil {
		t.Fatal(err)
	}
	waitSharedStoreLine(t, output, "shared-writer-starting")
	time.Sleep(200 * time.Millisecond)
	if err := hold.Commit(); err != nil {
		t.Fatal(err)
	}
	workloadStart := time.Now()
	latencies := make([]time.Duration, 0, writes)
	var peakWAL int64
	busyCheckpoints := 0
	for i := 1; i <= writes; i++ {
		if interval > 0 {
			time.Sleep(interval)
		}
		start := time.Now()
		if _, err := core.ExecContext(ctx, "INSERT INTO knowledges VALUES(?,'core write')", i); err != nil {
			t.Fatal(err)
		}
		latencies = append(latencies, time.Since(start))
		if i%4 == 0 {
			wal, err := os.Stat(path + "-wal")
			if err == nil {
				peakWAL = max(peakWAL, wal.Size())
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			var busy, frames, flushed int
			if err := core.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &frames, &flushed); err != nil {
				t.Fatal(err)
			}
			busyCheckpoints += busy
		}
	}
	for output.Scan() {
		t.Log(output.Text())
	}
	if err := output.Err(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Wait(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(latencies)
	t.Logf("Two-process workload %v, %d writes per process, Core P95 %v, P99 %v, sampled WAL peak %d bytes, PASSIVE busy reports %d",
		time.Since(workloadStart).Round(time.Millisecond), writes, latencies[len(latencies)*95/100-1],
		latencies[len(latencies)*99/100-1], peakWAL, busyCheckpoints)
	crash, crashInput, crashOutput := startSharedStoreProcess(t, ctx, host, path, "crash")
	waitSharedStoreLine(t, crashOutput, "shared-writer-ready")
	if _, err := fmt.Fprintln(crashInput, 1, time.Duration(0)); err != nil {
		t.Fatal(err)
	}
	waitSharedStoreLine(t, crashOutput, "shared-write-uncommitted")
	if err := crash.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := crash.Wait(); err == nil {
		t.Fatal("crash fixture exited successfully")
	}
	var nativeRows, extensionRows, interrupted int
	err = core.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM knowledges),
		(SELECT count(*) FROM ext_review_subjects),
		(SELECT count(*) FROM ext_review_subjects WHERE document_id='uncommitted')`).Scan(&nativeRows, &extensionRows, &interrupted)
	if err != nil || nativeRows != writes+1 || extensionRows != writes || interrupted != 0 {
		t.Fatalf("after Host crash, Core=%d Host=%d uncommitted=%d: %v", nativeRows, extensionRows, interrupted, err)
	}
	var checkpointBusy, frames, flushed int
	if err := core.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&checkpointBusy, &frames, &flushed); err != nil || checkpointBusy != 0 || frames != 0 {
		t.Fatalf("checkpoint after process crash: %d/%d/%d %v", checkpointBusy, frames, flushed, err)
	}
	if err := verifyDesktopCandidate(path); err != nil {
		t.Fatal(err)
	}
	rehearseSharedSplit(t, ctx, core, host, nativeRows, extensionRows)
}

func prepareMigrationFixture(t *testing.T, hostBinary string) string {
	t.Helper()
	app := t.TempDir()
	files := []string{
		"model-supervisor.exe",
		"resources/REVISION",
		"resources/llama-runtime/llama-server.exe",
		"resources/config/config.yaml",
		"resources/web/index.html",
	}
	for _, file := range files {
		path := filepath.Join(app, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("offline migration fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(app, "resources", "migrations", "sqlite"), 0700); err != nil {
		t.Fatal(err)
	}
	host, err := os.ReadFile(hostBinary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "extension-host.exe"), host, 0700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(app, "LanRAG Desktop.exe")
	originalArgs := os.Args
	os.Args = []string{executable, unifyDatabaseFlag}
	t.Cleanup(func() { os.Args = originalArgs })
	return executable
}

func sharedStoreCommand(ctx context.Context, host, path, role string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, host, "-test.run=^TestSharedStoreProcess$")
	cmd.Env = append(os.Environ(), "AGENTRAG_TEST_SHARED_ROLE="+role, "AGENTRAG_TEST_SHARED_PATH="+path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

func startSharedStoreProcess(t *testing.T, ctx context.Context, host, path, role string) (*exec.Cmd, io.WriteCloser, *bufio.Scanner) {
	t.Helper()
	cmd := sharedStoreCommand(ctx, host, path, role)
	cmd.Stdout = nil
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		input.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd, input, bufio.NewScanner(output)
}

func waitSharedStoreLine(t *testing.T, output *bufio.Scanner, expected string) {
	t.Helper()
	for output.Scan() {
		line := strings.TrimSpace(output.Text())
		if line == expected {
			return
		}
		t.Log(line)
	}
	t.Fatalf("Host SQLite process ended before %q: %v", expected, output.Err())
}
