package store

import (
	"context"
	"database/sql"
	"testing"
)

// TestRepeatingBudgetEndClearedOnUpgrade: an import before issue #151 could
// store an end on a month, quarter or year budget, which then refused every
// change; the upgrade clears it and keeps the end of a custom budget.
func TestRepeatingBudgetEndClearedOnUpgrade(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	rawUser(t, s, "alice")
	mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon) VALUES ('casa', 'alice', 'Casa', 'casa', 'blue', 'home')`)
	mustExec(t, s, `INSERT INTO budgets (id, user_id, category_id, period, start, end_date, created_at, updated_at) VALUES
		('b1', 'alice', 'casa', 'month', '2026-11-01', '2026-12-31', 'x', 'x'),
		('b2', 'alice', 'casa', 'custom', '2026-11-01', '2026-11-30', 'x', 'x')`)
	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 12`)
	if _, err := migrate(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	var end sql.NullString
	if err := s.db.QueryRow(`SELECT end_date FROM budgets WHERE id = 'b1'`).Scan(&end); err != nil || end.Valid {
		t.Fatalf("b1 end %v %v", end, err)
	}
	if err := s.db.QueryRow(`SELECT end_date FROM budgets WHERE id = 'b2'`).Scan(&end); err != nil || end.String != "2026-11-30" {
		t.Fatalf("b2 end %v %v", end, err)
	}
}
