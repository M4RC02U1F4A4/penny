// Package store keeps Penny's data in SQLite, and is the only package with
// SQL in it.
//
// Every method that reads or writes a user's data takes that user's id and
// filters on it: there is no way to reach a row without naming its owner.
//
// The queries stay in the subset PostgreSQL also accepts: numbered
// placeholders ($1), INSERT ... ON CONFLICT, no SQLite functions, no rowid.
// What is SQLite-only is in Open and init and says so. The one function of
// Penny's own, penny_fold, would be defined on PostgreSQL as
// unaccent(lower(…)).
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"modernc.org/sqlite" // the database/sql driver, pure Go

	"github.com/M4RC02U1F4A4/penny/backend/internal/fold"
)

// SQLite-only: penny_fold(text) is fold.String in SQL, for searches that
// ignore accents and case (issue #230). NULL stays NULL. Every connection
// the driver opens from now on has it.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("penny_fold", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			switch v := args[0].(type) {
			case nil:
				return nil, nil
			case string:
				return fold.String(v), nil
			case []byte:
				return fold.String(string(v)), nil
			default:
				return nil, fmt.Errorf("penny_fold: not text: %T", v)
			}
		})
}

// ErrNotFound is a row that does not exist or belongs to someone else: the
// two are never told apart.
var ErrNotFound = errors.New("not found")

// Conflict is a request the data refuses, with the stable code of the API.
type Conflict struct {
	Code   string
	Detail string
}

func (c *Conflict) Error() string { return c.Code + ": " + c.Detail }

func conflict(code, detail string) error { return &Conflict{Code: code, Detail: detail} }

// Invalid is input that breaks a rule of the domain, for one field.
type Invalid struct {
	Field  string
	Code   string
	Detail string
}

func (e *Invalid) Error() string { return e.Field + ": " + e.Code + ": " + e.Detail }

func invalid(field, code, detail string) error {
	return &Invalid{Field: field, Code: code, Detail: detail}
}

// Store is Penny's database.
type Store struct {
	// wmu lets one writing transaction in at a time: SQLite has one writer
	// anyway, and its busy handler is not fair. It is a channel so that a
	// caller waiting for it gives up when its context is done.
	wmu chan struct{}
	db  *sql.DB
	now func() time.Time
}

// Open opens (creating when missing) the database at path and brings its
// schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	// SQLite-only: connection settings, applied to every connection.
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	// The container's root is read-only: temporary tables and sort spills
	// stay in memory instead of failing on /tmp (issue #28).
	q.Add("_pragma", "temp_store(MEMORY)")
	q.Set("_txlock", "immediate")
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + q.Encode()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := copyBeforeMigrating(ctx, db, path); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("copy before migrating %s: %w", path, err)
	}
	if _, err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	if err := ensureAllSystemCategories(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("system categories %s: %w", path, err)
	}
	return &Store{db: db, now: time.Now, wmu: make(chan struct{}, 1)}, nil
}

// Ping runs a query on the database (the readiness probe).
func (s *Store) Ping(ctx context.Context) error {
	var n int
	return s.db.QueryRowContext(ctx, `SELECT 1`).Scan(&n)
}

// SetClock replaces the clock of the timestamps (tests).
func (s *Store) SetClock(now func() time.Time) { s.now = now }

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// NewID returns a fresh UUIDv7: random, and ordered by creation.
func NewID() string { return uuid.Must(uuid.NewV7()).String() }

func (s *Store) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// querier is what *sql.DB and *sql.Tx have in common.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// scanner is one row to read: a *sql.Row or the current row of *sql.Rows.
type scanner = interface{ Scan(...any) error }

// queryAll runs a query and reads every row with scan. The rows are closed,
// and an error that ends the iteration early is returned as an error, never
// as a shorter list.
func queryAll[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// inList appends ids to args and returns the placeholders of an IN (…)
// list for them, numbered after the arguments already there: "$2, $3".
func inList(args []any, ids []string) ([]any, string) {
	ph := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		ph[i] = fmt.Sprintf("$%d", len(args))
	}
	return args, strings.Join(ph, ", ")
}

// scanString reads a row of one text column.
func scanString(row scanner) (string, error) {
	var s string
	err := row.Scan(&s)
	return s, err
}

// write runs fn in one writing transaction. Waiting for the other writes
// ends with ctx.
func (s *Store) write(ctx context.Context, fn func(tx *sql.Tx) error) error {
	select {
	case s.wmu <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.wmu }()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// read runs fn in one read transaction, so a report sees one state.
func (s *Store) read(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return fn(tx)
}

// belowLimit refuses one more row of table for the user when they already
// have max of them (package limits).
func belowLimit(ctx context.Context, q querier, userID, table string, max int) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	if n >= max {
		return conflict("limit_reached", fmt.Sprintf("a user has at most %d rows of %s", max, table))
	}
	return nil
}

// isUnique reports a UNIQUE violation on a constraint whose columns include
// column (SQLite's message names them: "UNIQUE constraint failed: t.a, t.b").
func isUnique(err error, column string) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	return strings.Contains(m, "UNIQUE constraint failed") && strings.Contains(m, column)
}

// strPtr is a nullable text column as a pointer: nil for NULL.
func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	s := n.String
	return &s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// key is the case-insensitive form of a name.
func key(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// DB exposes the database to tests of other packages that check what was
// (not) stored. Production code never uses it.
func (s *Store) DB() *sql.DB { return s.db }
