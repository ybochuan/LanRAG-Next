package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
)

// SQLiteBusy includes extended result codes such as SQLITE_BUSY_SNAPSHOT.
func SQLiteBusy(err error) bool {
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == 5
}

// SQLiteUnavailable reports the lock/open errors that permit a read-only
// native view to degrade to extension-only data. Corruption, malformed SQL and
// schema errors are deliberately not included.
func SQLiteUnavailable(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	switch sqliteErr.Code() & 0xff {
	case 5, 6, 14: // SQLITE_BUSY, SQLITE_LOCKED, SQLITE_CANTOPEN
		return true
	default:
		return false
	}
}

// NativeSchema is the fixed schema alias for ordinary Core tables in ViewNative.
func (db *DB) NativeSchema() string {
	if db.shared {
		return "main"
	}
	return "weknora"
}

// ViewNative reads both domains through one read-only transaction. Separate
// deployment files use a request-scoped read-only attachment.
func (db *DB) ViewNative(ctx context.Context, nativePath string, read func(*sql.Tx) error) error {
	if nativePath == "" || nativePath == ":memory:" || strings.HasPrefix(nativePath, "file:") {
		return errors.New("native SQLite filesystem path required")
	}
	select {
	case <-db.closed:
		return ErrClosed
	default:
	}
	native, err := filepath.Abs(nativePath)
	if err != nil {
		return err
	}
	if db.shared {
		core, err := os.Stat(db.path)
		if err != nil {
			return err
		}
		file, err := os.Stat(native)
		if err != nil {
			return err
		}
		if !os.SameFile(core, file) {
			return errors.New("shared SQLite native path does not identify the open database")
		}
		return db.View(ctx, read)
	}
	reader, err := sql.Open("sqlite", readOnlyFileURI(db.path))
	if err != nil {
		return err
	}
	defer reader.Close()
	conn, err := reader.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `ATTACH DATABASE ? AS weknora`, readOnlyFileURI(native)); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, `PRAGMA query_only=ON`); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := read(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func readOnlyFileURI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	return u.String()
}
