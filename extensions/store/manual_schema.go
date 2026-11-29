package store

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
)

// ErrManualSchema means existing DDL cannot be proven to be an exact, complete
// prefix of our migrations. Never reset, skip statements, or stamp this schema.
var ErrManualSchema = errors.New("untracked extension schema differs from published migrations; database preserved")

type schemaReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func schemaSnapshot(ctx context.Context, q schemaReader) (map[string]string, error) {
	return schemaObjects(ctx, q, "AND tbl_name <> 'ext_schema_migrations'")
}

func schemaObjects(ctx context.Context, q schemaReader, predicate string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT type,name,tbl_name,COALESCE(sql,'') FROM main.sqlite_schema WHERE name NOT GLOB 'sqlite_*' "+predicate+" ORDER BY type,name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var kind, name, table, ddl string
		if err := rows.Scan(&kind, &name, &table, &ddl); err != nil {
			return nil, err
		}
		// Preserve quoted whitespace and comment boundaries; only line-ending
		// differences and outer whitespace are irrelevant to an exact snapshot.
		result[kind+":"+name] = schemaObjectValue(table, ddl)
	}
	return result, rows.Err()
}

func schemaObjectValue(table, ddl string) string {
	return table + ":" + strings.TrimSpace(strings.ReplaceAll(ddl, "\r\n", "\n"))
}

// adoptManualSchema runs inside the same write transaction as normal migration.
// Only an exact known DDL prefix with valid foreign keys may gain history rows.
func adoptManualSchema(ctx context.Context, tx *sql.Tx, shared bool) error {
	var history int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE name='ext_schema_migrations'").Scan(&history); err != nil {
		return err
	}
	if history != 0 {
		return nil
	}
	const withoutHistory = "AND tbl_name <> 'ext_schema_migrations'"
	predicate := withoutHistory
	if shared {
		predicate += " AND tbl_name GLOB 'ext_*'"
	}
	actual, err := schemaObjects(ctx, tx, predicate)
	if err != nil || len(actual) == 0 {
		return err
	}
	if shared {
		return ErrManualSchema
	}
	reference, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer reference.Close()
	reference.SetMaxOpenConns(1)
	// The manual-schema contract covers the first 32 published migrations. The
	// ordered catalog is the single source for that prefix; no separate list can
	// drift when a migration file is edited.
	const manualSchemaMigrationCount = 32
	for i := 1; i <= manualSchemaMigrationCount; i++ {
		if _, err := reference.ExecContext(ctx, migrationSQL(i)); err != nil {
			return err
		}
		expected, err := schemaSnapshot(ctx, reference)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(actual, expected) {
			continue
		}
		if err := checkExtensionForeignKeys(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "CREATE TABLE ext_schema_migrations(version INTEGER PRIMARY KEY)"); err != nil {
			return err
		}
		for n := 1; n <= i; n++ {
			if _, err := tx.ExecContext(ctx, "INSERT INTO ext_schema_migrations VALUES(?)", n); err != nil {
				return err
			}
		}
		return nil
	}
	return ErrManualSchema
}
