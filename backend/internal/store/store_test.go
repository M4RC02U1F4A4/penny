package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// openTest opens a fresh database under t.TempDir() (tmpfs on the VM).
func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir()+"/penny.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	s.SetClock(func() time.Time { return time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC) })
	return s
}

func exec(t *testing.T, s *Store, q string, args ...any) error {
	t.Helper()
	_, err := s.db.ExecContext(context.Background(), q, args...)
	return err
}

func mustExec(t *testing.T, s *Store, q string, args ...any) {
	t.Helper()
	if err := exec(t, s, q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func rawUser(t *testing.T, s *Store, id string) {
	mustExec(t, s, `INSERT INTO users (id, username, username_key, password_hash, role, created_at)
		VALUES ($1, $1, $1, 'x', 'user', '2026-11-30T10:00:00Z')`, id)
}

func rawAccount(t *testing.T, s *Store, id, user string) {
	mustExec(t, s, `INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, created_at)
		VALUES ($1, $2, $1, 'cash', 'current', 'blue', 'bank', '2026-01-01', '2026-11-30T10:00:00Z')`, id, user)
}

// Issue #78: a write waiting for the lock gives up with its context.
func TestWriteLockRespectsContext(t *testing.T) {
	s := openTest(t)
	release := make(chan struct{})
	held := make(chan struct{})
	go func() {
		_ = s.write(context.Background(), func(tx *sql.Tx) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.write(ctx, func(tx *sql.Tx) error { return nil }) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the write waited past its context")
	}
}

// Issue #85: a copy of the database before pending migrations, the three
// most recent copies kept.
func TestCopyBeforeMigrating(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "penny.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	rawUser(t, s, "alice")
	copies := func() []string {
		m, _ := filepath.Glob(filepath.Join(dir, "penny-pre-*.db"))
		return m
	}
	if c := copies(); len(c) != 0 {
		t.Fatalf("a new database was copied: %v", c)
	}
	// Three older copies, oldest first.
	for i, name := range []string{"penny-pre-old-a.db", "penny-pre-old-b.db", "penny-pre-old-c.db"} {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := os.Chtimes(f, when, when); err != nil {
			t.Fatal(err)
		}
	}
	// Migration 0002 is pending again (it can run twice; 0003 adds a
	// column and could not).
	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 2`)
	var before int
	if err := s.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	s, err = Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	want := filepath.Join(dir, fmt.Sprintf("penny-pre-%04d.db", before))
	got := copies()
	sort.Strings(got)
	if len(got) != 3 || !slices.Contains(got, want) || slices.Contains(got, filepath.Join(dir, "penny-pre-old-a.db")) {
		t.Fatalf("copies %v, want %s and the two newest old ones", got, want)
	}
	c, err := sql.Open("sqlite", "file:"+want+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var users, version int
	if err := c.QueryRow(`SELECT (SELECT COUNT(*) FROM users), (SELECT MAX(version) FROM schema_migrations)`).Scan(&users, &version); err != nil || users != 1 || version != before {
		t.Fatalf("copy: %d users, version %d, %v", users, version, err)
	}

	// Nothing pending: no new copy.
	_ = s.Close()
	if err := os.Remove(want); err != nil {
		t.Fatal(err)
	}
	s, err = Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(copies(), want) {
		t.Fatal("copied with nothing to migrate")
	}
}

// Issue #86: a failing read of the setting is an error, not "closed".
func TestRegistrationReadError(t *testing.T) {
	s := openTest(t)
	rawUser(t, s, "alice")
	mustExec(t, s, `DROP TABLE settings`)
	if r, err := s.Registration(context.Background()); err == nil {
		t.Fatalf("no error, registration %q", r)
	}
}

func TestMigrateTwice(t *testing.T) {
	s := openTest(t)
	n, err := migrate(context.Background(), s.db)
	if err != nil || n != 0 {
		t.Fatalf("second migrate applied %d, %v", n, err)
	}
}

func TestCompositeKeyRefusesOtherUser(t *testing.T) {
	s := openTest(t)
	rawUser(t, s, "alice")
	rawUser(t, s, "bob")
	rawAccount(t, s, "bob-current", "bob")
	err := exec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, created_at, updated_at)
		VALUES ('t1', 'alice', 'bob-current', '2026-11-30', -3850, 'x', 'x')`)
	if !isForeignKey(err) {
		t.Fatalf("cross-user reference accepted: %v", err)
	}
}

func isForeignKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

func TestDeleteUserCascades(t *testing.T) {
	s := openTest(t)
	rawUser(t, s, "alice")
	rawAccount(t, s, "a1", "alice")
	rawAccount(t, s, "a2", "alice")
	mustExec(t, s, `INSERT INTO transfers (id, user_id, from_account_id, to_account_id, date, amount, created_at, updated_at)
		VALUES ('tr', 'alice', 'a1', 'a2', '2026-11-27', 40000, 'x', 'x')`)
	mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, transfer_id, leg, created_at, updated_at)
		VALUES ('t1', 'alice', 'a1', '2026-11-27', -40000, 'tr', 'out', 'x', 'x')`)
	mustExec(t, s, `DELETE FROM users WHERE id = 'alice'`)
	for _, table := range []string{"accounts", "transfers", "transactions"} {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows left (%v)", table, n, err)
		}
	}
}

// Issue #28: temporary storage stays in memory (2), never on a read-only
// disk.
func TestTempStoreInMemory(t *testing.T) {
	s := openTest(t)
	var v int
	if err := s.db.QueryRow(`PRAGMA temp_store`).Scan(&v); err != nil || v != 2 {
		t.Fatalf("temp_store %d %v", v, err)
	}
}
