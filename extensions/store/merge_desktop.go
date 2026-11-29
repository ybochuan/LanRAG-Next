package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"modernc.org/sqlite"
)

// MergeDesktopDB builds a candidate from a stopped desktop profile. The caller
// must hold the profile lock and supply a private, empty staging directory.
// Both input databases are opened read-only and the staging directory is never
// selected by the desktop launcher.
func MergeDesktopDB(ctx context.Context, profile, staging string) error {
	if !filepath.IsAbs(profile) || !filepath.IsAbs(staging) {
		return errors.New("desktop migration requires absolute directories")
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("desktop database staging directory must be empty")
	}
	candidate := filepath.Join(staging, "weknora.db")
	source := filepath.Join(staging, "agentrag_ext.db")
	if err := backupSQLite(ctx, filepath.Join(profile, "weknora.db"), candidate); err != nil {
		return fmt.Errorf("snapshot Core database: %w", err)
	}
	if err := backupSQLite(ctx, filepath.Join(profile, "agentrag_ext.db"), source); err != nil {
		return fmt.Errorf("snapshot extension database: %w", err)
	}
	legacy, err := OpenDurable(ctx, source)
	if err != nil {
		return fmt.Errorf("prepare extension snapshot: %w", err)
	}
	if err := legacy.Close(); err != nil {
		return err
	}
	if err := copyExtensionSchema(ctx, candidate, source); err != nil {
		return fmt.Errorf("merge extension schema: %w", err)
	}
	return os.Remove(source)
}

func backupSQLite(ctx context.Context, source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("SQLite backup source must be an existing nonempty file")
	}
	reserved, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err := reserved.Close(); err != nil {
		return err
	}
	reader, err := sql.Open("sqlite", dataSource(source, true))
	if err != nil {
		return err
	}
	defer reader.Close()
	conn, err := reader.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(driver any) (err error) {
		backup, err := driver.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		}).NewBackup(existingWriterSource(destination, false))
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, backup.Finish()) }()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			more, err := backup.Step(256)
			if err != nil || !more {
				return err
			}
		}
	})
}

func copyExtensionSchema(ctx context.Context, candidate, source string) error {
	writers, conn, err := reserveWriter(ctx, "sqlite", existingWriterSource(candidate, true))
	if err != nil {
		return err
	}
	defer writers.Close()
	defer conn.Close()
	if err := verifySharedWriter(ctx, conn); err != nil {
		return err
	}
	if err := removeEmptyNativeExtensionCopies(ctx, conn); err != nil {
		return err
	}
	return copyExtensionDomain(ctx, conn, source, false)
}

func copyExtensionDomain(ctx context.Context, conn *sql.Conn, source string, sharedSource bool) error {
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS legacy", readOnlyFileURI(source)); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !sharedSource {
		var integrity string
		if err := tx.QueryRowContext(ctx, "PRAGMA legacy.integrity_check").Scan(&integrity); err != nil {
			return err
		}
		if integrity != "ok" {
			return errors.New("extension snapshot failed integrity_check")
		}
	}
	objects, err := legacyObjects(ctx, tx, sharedSource)
	if err != nil {
		return err
	}
	if err := verifyExtensionSchema(ctx, objects); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys=ON"); err != nil {
		return err
	}
	// Foreign key parents may obtain their uniqueness from a separate index.
	// Install those indexes before the first insert; install triggers afterward.
	for _, object := range objects {
		if object.kind != "table" && object.kind != "index" {
			continue
		}
		if object.name == "ext_schema_migrations" {
			object.ddl = createMigrationHistory
		}
		if _, err := tx.ExecContext(ctx, object.ddl); err != nil {
			return fmt.Errorf("create extension object %s: %w", object.name, err)
		}
	}
	for _, object := range objects {
		switch object.kind {
		case "table":
			if err := copyExtensionRows(ctx, tx, object.name); err != nil {
				return fmt.Errorf("copy extension table %s: %w", object.name, err)
			}
		case "view", "trigger":
			if _, err := tx.ExecContext(ctx, object.ddl); err != nil {
				return fmt.Errorf("create extension object %s: %w", object.name, err)
			}
		}
	}
	// Copy high-water marks even when the last allocated row was deleted.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM main.sqlite_sequence WHERE name GLOB 'ext_*';
		INSERT INTO main.sqlite_sequence(name,seq)
			SELECT name,seq FROM legacy.sqlite_sequence WHERE name GLOB 'ext_*'`); err != nil {
		return err
	}
	if err := checkExtensionForeignKeys(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// The audited legacy Core profile contains the first five extension schemas
// and the consistency triggers from migration 7. Replace these copies only
// on the staged file, after proving every object and every empty table.
func removeEmptyNativeExtensionCopies(ctx context.Context, conn *sql.Conn) error {
	actual, err := schemaObjects(ctx, conn, "AND tbl_name GLOB 'ext_*'")
	if err != nil || len(actual) == 0 {
		return err
	}
	reference, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer reference.Close()
	reference.SetMaxOpenConns(1)
	for _, version := range []int{1, 2, 3, 4, 5, 7} {
		if _, err := reference.ExecContext(ctx, migrationSQL(version)); err != nil {
			return err
		}
	}
	expected, err := schemaObjects(ctx, reference, "")
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, expected) {
		return errors.New("unrecognized extension objects in Core snapshot")
	}
	// Temporarily disable FK actions only while removing verified empty
	// copies; native tables cannot be changed by a cascading drop.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tables, err := extensionTables(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		name := "main." + quoteIdentifier(table)
		var nonempty int
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+name+")").Scan(&nonempty); err != nil {
			return err
		}
		if nonempty != 0 {
			return fmt.Errorf("Core snapshot contains extension data in %s", table)
		}
		if _, err := tx.ExecContext(ctx, "DROP TABLE "+name); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
	return err
}

type extensionObject struct{ kind, name, owner, ddl string }

func legacyObjects(ctx context.Context, tx *sql.Tx, sharedSource bool) ([]extensionObject, error) {
	rows, err := tx.QueryContext(ctx, `SELECT type,name,tbl_name,sql FROM legacy.sqlite_schema
		WHERE name NOT GLOB 'sqlite_*' AND sql IS NOT NULL
		  AND (NOT ? OR tbl_name GLOB 'ext_*')
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'view' THEN 2 ELSE 3 END, name`, sharedSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var objects []extensionObject
	for rows.Next() {
		var obj extensionObject
		if err := rows.Scan(&obj.kind, &obj.name, &obj.owner, &obj.ddl); err != nil {
			return nil, err
		}
		objects = append(objects, obj)
	}
	return objects, rows.Err()
}

func verifyExtensionSchema(ctx context.Context, objects []extensionObject) error {
	reference, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer reference.Close()
	reference.SetMaxOpenConns(1)
	ref, err := reference.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer ref.Rollback()
	if err := migrateSchema(ctx, ref, false); err != nil {
		return err
	}
	expected, err := schemaSnapshot(ctx, ref)
	if err != nil {
		return err
	}
	actual := make(map[string]string, len(objects))
	for _, obj := range objects {
		if obj.kind != "table" || obj.name != "ext_schema_migrations" {
			actual[obj.kind+":"+obj.name] = schemaObjectValue(obj.owner, obj.ddl)
		}
	}
	// Automatic indexes are generated by the canonical table DDL.
	for name, value := range expected {
		if value[len(value)-1] == ':' {
			delete(expected, name)
		}
	}
	if !reflect.DeepEqual(actual, expected) {
		return ErrManualSchema
	}
	return nil
}

func copyExtensionRows(ctx context.Context, tx *sql.Tx, name string) error {
	table := quoteIdentifier(name)
	target, source := "main."+table, "legacy."+table
	// Published extension tables are rowid tables. Some workbench queries
	// order by rowid, so copy physical row identities together with columns.
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+source+" LIMIT 0")
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	if err := errors.Join(err, rows.Close()); err != nil {
		return err
	}
	columnList := "rowid"
	for _, column := range columns {
		columnList += "," + quoteIdentifier(column)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO "+target+"("+columnList+") SELECT "+columnList+" FROM "+source); err != nil {
		return err
	}
	var equal int
	err = tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM "+target+") = (SELECT count(*) FROM "+source+
		") AND NOT EXISTS (SELECT "+columnList+" FROM "+source+" EXCEPT SELECT "+columnList+" FROM "+target+")").Scan(&equal)
	if err == nil && equal != 1 {
		return errors.New("extension row verification failed")
	}
	return err
}
