package store

import (
	"context"
	"database/sql"
	"errors"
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
