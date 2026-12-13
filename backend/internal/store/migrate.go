package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Migrations are numbered NNNN_name.sql files. A released file is never
// edited: a schema change is a new file.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	version int
	name    string
	sql     string
}

// migrations returns the embedded migrations in the order they apply.
func migrations() ([]migration, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	out := make([]migration, 0, len(names))
	seen := make(map[int]string, len(names))
	for _, path := range names {
		name := strings.TrimPrefix(path, "migrations/")
		number, _, ok := strings.Cut(name, "_")
		version, err := strconv.Atoi(number)
		if !ok || err != nil || version < 1 {
			return nil, fmt.Errorf("migration %s: the name must be NNNN_name.sql", name)
		}
		if other, dup := seen[version]; dup {
			return nil, fmt.Errorf("migrations %s and %s have the same number", other, name)
		}
		seen[version] = name
		body, err := migrationFiles.ReadFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: version, name: name, sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// migrate applies the migrations the database has not seen yet, each in its
// own transaction together with its row in schema_migrations, and returns
// how many it applied.
func migrate(ctx context.Context, db *sql.DB) (int, error) {
	all, err := migrations()
	if err != nil {
		return 0, err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		return 0, fmt.Errorf("create schema_migrations: %w", err)
	}
	if err := refuseUnknownVersions(ctx, db, all); err != nil {
		return 0, err
	}

	applied := 0
	for _, m := range all {
		done, err := applyMigration(ctx, db, m)
		if err != nil {
			return applied, fmt.Errorf("migration %s: %w", m.name, err)
		}
		if done {
			applied++
		}
	}
	return applied, nil
}

// refuseUnknownVersions refuses a database that holds a migration this
// binary does not have: a newer Penny migrated it, and this one would run
// on a schema it does not know (issue #211).
func refuseUnknownVersions(ctx context.Context, db *sql.DB, all []migration) error {
	known := make(map[int]bool, len(all))
	newest := 0
	for _, m := range all {
		known[m.version] = true
		newest = max(newest, m.version)
	}
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return err
		}
		if !known[v] {
			return fmt.Errorf("the database has schema version %d, which this binary does not know (it knows up to %d): run a newer Penny, or put back the copy taken before the upgrade", v, newest)
		}
	}
	return rows.Err()
}

// keepCopies is how many copies taken before migrating stay next to the
// database.
const keepCopies = 3

// copyBeforeMigrating writes a copy of the database at path, next to it, as
// penny-pre-<schema version>.db, when it has a schema and migrations are
// pending, then keeps only the keepCopies most recent copies. A copy of
// that version already there is kept as it is: it was taken before the
// same migrations, which rolled back.
//
// SQLite-only: sqlite_master and VACUUM INTO.
func copyBeforeMigrating(ctx context.Context, db *sql.DB, path string) error {
	var tables int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tables); err != nil {
		return err
	}
	if tables == 0 {
		return nil // a new database
	}
	applied := map[int]bool{}
	current := 0
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
		current = max(current, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	all, err := migrations()
	if err != nil {
		return err
	}
	pending := false
	for _, m := range all {
		pending = pending || !applied[m.version]
	}
	if current == 0 || !pending {
		return nil
	}

	dir := filepath.Dir(path)
	target := filepath.Join(dir, fmt.Sprintf("penny-pre-%04d.db", current))
	switch _, err := os.Stat(target); {
	case errors.Is(err, fs.ErrNotExist):
		if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, target); err != nil {
			return fmt.Errorf("copy to %s: %w", target, err)
		}
	case err != nil:
		return err
	}

	copies, err := filepath.Glob(filepath.Join(dir, "penny-pre-*.db"))
	if err != nil {
		return err
	}
	mtime := map[string]int64{}
	for _, c := range copies {
		info, err := os.Stat(c)
		if err != nil {
			return err
		}
		mtime[c] = info.ModTime().UnixNano()
	}
	sort.Slice(copies, func(i, j int) bool { return mtime[copies[i]] > mtime[copies[j]] })
	for _, old := range copies[min(keepCopies, len(copies)):] {
		if err := os.Remove(old); err != nil {
			return err
		}
	}
	return nil
}

// foreignKeysOff is the first line of a migration that rebuilds a table:
// SQLite asks for foreign keys off while a table is dropped and renamed,
// and that can only change outside a transaction. Such a migration runs on
// a connection of its own, checks every foreign key before it commits, and
// turns them back on. SQLite-only, like the rebuild itself.
const foreignKeysOff = "-- penny:foreign-keys-off\n"

func applyMigration(ctx context.Context, db *sql.DB, m migration) (done bool, err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	rebuild := strings.HasPrefix(m.sql, foreignKeysOff)
	if rebuild {
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
			return false, err
		}
		defer func() {
			if _, onErr := conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`); onErr != nil {
				// Never give the pool back a connection without foreign keys.
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
				if err == nil {
					err = onErr
				}
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = $1`, m.version).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return false, err
	}
	if rebuild {
		var table string
		switch err := tx.QueryRowContext(ctx, `SELECT "table" FROM pragma_foreign_key_check`).Scan(&table); {
		case err == nil:
			return false, fmt.Errorf("a row of %s breaks a foreign key", table)
		case !errors.Is(err, sql.ErrNoRows):
			return false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, m.version); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
