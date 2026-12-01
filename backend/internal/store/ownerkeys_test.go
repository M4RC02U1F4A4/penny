package store

import (
	"context"
	"testing"
)

// ownerWorld is alice and bob, each with an account, an event and a split
// with one part, written straight to the database.
func ownerWorld(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	for _, u := range []string{"alice", "bob"} {
		rawUser(t, s, u)
		rawAccount(t, s, u+"-card", u)
		mustExec(t, s, `INSERT INTO events (id, user_id, name, amount, icon, color, created_at, updated_at)
			VALUES ($1, $2, 'Vacanza al mare', 150000, 'plane', 'blue', 'x', 'x')`, u+"-event", u)
		mustExec(t, s, `INSERT INTO splits (id, user_id, account_id, date, event_id, created_at, updated_at)
			VALUES ($1, $2, $3, '2026-11-28', $4, 'x', 'x')`, u+"-split", u, u+"-card", u+"-event")
		mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, event_id, split_id, split_position, created_at, updated_at)
			VALUES ($1, $2, $3, '2026-11-28', -1800, $4, $5, 0, 'x', 'x')`, u+"-part", u, u+"-card", u+"-event", u+"-split")
	}
	return s
}

// The schema refuses a row of alice that points at bob's split, event,
// account or transaction (issue #150).
func TestOwnerForeignKeys(t *testing.T) {
	s := ownerWorld(t)
	for name, q := range map[string]string{
		"split_id":            `UPDATE transactions SET split_id = 'bob-split' WHERE id = 'alice-part'`,
		"event_id":            `UPDATE transactions SET event_id = 'bob-event' WHERE id = 'alice-part'`,
		"fee_cost_account_id": `UPDATE transactions SET fee_cost_account_id = 'bob-card' WHERE id = 'alice-part'`,
		"cashback_account_id": `UPDATE transactions SET cashback_account_id = 'bob-card' WHERE id = 'alice-part'`,
		"cashback_of":         `UPDATE transactions SET cashback_of = 'bob-part' WHERE id = 'alice-part'`,
		"splits.event_id":     `UPDATE splits SET event_id = 'bob-event' WHERE id = 'alice-split'`,
	} {
		if err := exec(t, s, q); err == nil {
			t.Errorf("%s: another user's row was accepted", name)
		}
	}
	mustExec(t, s, `UPDATE transactions SET event_id = NULL, split_id = NULL WHERE id = 'alice-part'`)
}

// The migration that rebuilds the tables keeps every row and link, and
// leaves the foreign keys on.
func TestOwnerForeignKeysMigrationKeepsData(t *testing.T) {
	s := ownerWorld(t)
	ctx := context.Background()
	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 13`)
	if _, err := migrate(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE split_id IS NOT NULL AND event_id IS NOT NULL`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("parts %d %v", n, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM splits WHERE event_id IS NOT NULL`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("splits %d %v", n, err)
	}
	for i := 0; i < 4; i++ { // every connection of the pool
		if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("foreign keys %d %v", n, err)
		}
	}
	if err := exec(t, s, `UPDATE transactions SET split_id = 'bob-split' WHERE id = 'alice-part'`); err == nil {
		t.Fatal("foreign keys not enforced after the migration")
	}
}

// A row that breaks a foreign key stops the migration, which rolls back.
func TestOwnerForeignKeysMigrationRefusesBrokenRows(t *testing.T) {
	s := ownerWorld(t)
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`PRAGMA foreign_keys = OFF`, `UPDATE transactions SET split_id = 'bob-split' WHERE id = 'alice-part'`, `PRAGMA foreign_keys = ON`} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close()
	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 13`)
	if _, err := migrate(ctx, s.db); err == nil {
		t.Fatal("migration applied over a broken row")
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 13`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("version 13 recorded: %d %v", n, err)
	}
}
