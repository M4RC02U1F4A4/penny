package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// Issue #231: a series stored before the weekend shift existed comes out of
// the migration with none, and keeps posting on its nominal Saturday.
func TestSeriesBeforeWeekendShiftKeepPostingOnTheDay(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "penny.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	all, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if m.version >= 22 {
			break
		}
		if _, err := applyMigration(ctx, db, m); err != nil {
			t.Fatalf("%s: %v", m.name, err)
		}
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, username_key, password_hash, role, created_at) VALUES ('alice', 'alice', 'alice', 'x', 'user', '2026-11-30T10:00:00Z')`,
		`INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, created_at)
			VALUES ('conto', 'alice', 'Conto corrente', 'cash', 'current', 'blue', 'bank', '2026-01-01', '2026-11-30T10:00:00Z')`,
		`INSERT INTO series (id, user_id, kind, account_id, amount, description, every_n, unit, anchor_date, start_date, created_on, created_at, updated_at)
			VALUES ('affitto', 'alice', 'transaction', 'conto', -50000, 'Affitto', 1, 'month', '2026-11-02', '2026-11-02', '2026-11-30', '2026-11-30T10:00:00Z', '2026-11-30T10:00:00Z')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = db.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	today := civil.MustParse("2027-01-02") // a Saturday
	sr, err := s.GetSeries(ctx, "alice", "affitto", civil.MustParse("2026-12-03"))
	if err != nil {
		t.Fatal(err)
	}
	if sr.WeekendShift != ShiftNone || sr.NextDue == nil || sr.NextDue.String() != "2027-01-02" {
		t.Fatalf("shift %q, next due %v", sr.WeekendShift, sr.NextDue)
	}
	if posted, _, errs := s.RunDue(ctx, today); posted != 2 || len(errs) != 0 {
		t.Fatalf("posted %d, errors %v", posted, errs)
	}
	var last string
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(date) FROM transactions WHERE user_id = 'alice'`).Scan(&last); err != nil || last != "2027-01-02" {
		t.Fatalf("last posted on %q (%v)", last, err)
	}
}
