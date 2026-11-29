package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"modernc.org/sqlite"
)

const sharedWriterDriver = "agentrag-shared-sqlite"

// ErrSharedDatabase indicates that the Core file or its SQLite settings do not
// satisfy the shared-mode contract.
var ErrSharedDatabase = errors.New("shared SQLite requires a migrated Core database in WAL mode")

func init() {
	driver := &sqlite.Driver{}
	driver.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		return conn.(sqlite.AuthorizerRegisterer).RegisterAuthorizer(authorizeExtensionWriter)
	})
	sql.Register(sharedWriterDriver, driver)
}

// OpenSharedDurable opens an existing Core WAL file. The host owns only its
// extension schema and retains FULL synchronous writes for durable intents.
func OpenSharedDurable(ctx context.Context, corePath string) (*DB, error) {
	return open(ctx, corePath, true, true)
}

func existingWriterSource(path string, enableWAL bool) string {
	u, err := url.Parse(dataSource(path, false, true))
	if err != nil {
		panic(err) // dataSource only produces encoded SQLite file URIs.
	}
	q := u.Query()
	q.Set("mode", "rw")
	if !enableWAL {
		pragmas := q["_pragma"]
		q.Del("_pragma")
		for _, pragma := range pragmas {
			if pragma != "journal_mode(WAL)" {
				q.Add("_pragma", pragma)
			}
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func verifySharedWriter(ctx context.Context, conn *sql.Conn) error {
	var journal, version, sourceID string
	var sync, busy, foreignKeys, checkpoint, nativeTables int
	if err := conn.QueryRowContext(ctx, "PRAGMA wal_autocheckpoint").Scan(&checkpoint); err != nil {
		return err
	}
	err := conn.QueryRowContext(ctx, `SELECT sqlite_version(), sqlite_source_id(),
		(SELECT journal_mode FROM pragma_journal_mode), (SELECT synchronous FROM pragma_synchronous),
		(SELECT timeout FROM pragma_busy_timeout), (SELECT foreign_keys FROM pragma_foreign_keys),
		(SELECT count(*) FROM main.sqlite_schema WHERE type='table'
		  AND name IN ('schema_migrations','knowledge_bases','knowledges','chunks'))`).
		Scan(&version, &sourceID, &journal, &sync, &busy, &foreignKeys, &nativeTables)
	if err != nil {
		return err
	}
	var major, minor, patch int
	if _, err := fmt.Sscanf(version, "%d.%d.%d", &major, &minor, &patch); err != nil ||
		major*1000000+minor*1000+patch < 3051003 || sourceID == "" ||
		journal != "wal" || sync != 2 || busy != 5000 || foreignKeys != 1 || checkpoint != 1000 || nativeTables != 4 {
		return ErrSharedDatabase
	}
	return nil
}

// Runtime writes cannot mutate native rows, change connection policy or issue
// DDL. The published migrations use their own startup transaction.
func authorizeExtensionWriter(action sqlite.AuthorizerActionCode, arg1, arg2, database, _ string) sqlite.AuthorizerReturnCode {
	extension := database == "main" && strings.HasPrefix(arg1, "ext_")
	switch action {
	case sqlite.AuthInsert, sqlite.AuthUpdate, sqlite.AuthDelete:
		if extension {
			return sqlite.AuthorizerOK
		}
	case sqlite.AuthRead:
		if extension || arg1 == "json_each" || arg1 == "json_tree" {
			return sqlite.AuthorizerOK
		}
	case sqlite.AuthSelect, sqlite.AuthTransaction, sqlite.AuthSavepoint, sqlite.AuthRecursive:
		return sqlite.AuthorizerOK
	case sqlite.AuthFunction:
		if arg2 != "load_extension" {
			return sqlite.AuthorizerOK
		}
	case sqlite.AuthPragma:
		if arg1 == "table_info" && strings.HasPrefix(arg2, "ext_") && (database == "" || database == "main") {
			return sqlite.AuthorizerOK
		}
	}
	return sqlite.AuthorizerDeny
}

func extensionTables(ctx context.Context, q schemaReader) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name FROM main.sqlite_schema WHERE type='table' AND name GLOB 'ext_*' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func checkExtensionForeignKeys(ctx context.Context, q schemaReader) error {
	tables, err := extensionTables(ctx, q)
	if err != nil {
		return err
	}
	for _, table := range tables {
		rows, err := q.QueryContext(ctx, "PRAGMA main.foreign_key_check("+quoteIdentifier(table)+")")
		if err != nil {
			return err
		}
		invalid := rows.Next()
		rowErr := errors.Join(rows.Err(), rows.Close())
		if invalid {
			return fmt.Errorf("%s: %w", table, ErrManualSchema)
		}
		if rowErr != nil {
			return rowErr
		}
	}
	return nil
}
