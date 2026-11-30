package store

import (
	"context"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// TestSystemCategoriesUpgrade brings two users of an installation older than
// issue #15 (system categories Commissioni and Spese di gestione, both top
// level) up to date: Commissioni is deleted when unused and kept as an
// ordinary category when used; Investimenti is created, Spese di gestione
// goes under it; a name the user already took gets " (automatica)".
func TestSystemCategoriesUpgrade(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	for _, u := range []string{"alice", "bob"} {
		rawUser(t, s, u)
		mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon, system_key, sort_order)
			VALUES ($1, $2, 'Commissioni', 'commissioni', '#c026d3', 'receipt', 'fees', 1000),
			       ($3, $2, 'Spese di gestione', 'spese di gestione', '#b45309', 'settings', 'investment_fees', 1001)`,
			u+"-fees", u, u+"-gestione")
	}
	mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon) VALUES ('alice-inv', 'alice', 'Investimenti', 'investimenti', '#000000', 'tag')`)
	rawAccount(t, s, "bob-current", "bob")
	mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, category_id, created_at, updated_at)
		VALUES ('t1', 'bob', 'bob-current', '2026-11-30', -150, 'bob-fees', 'x', 'x')`)

	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 2`)
	if _, err := migrate(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if err := ensureAllSystemCategories(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if err := ensureAllSystemCategories(ctx, s.db); err != nil { // idempotent
		t.Fatal(err)
	}

	if _, err := s.GetCategory(ctx, "alice", "alice-fees"); err != ErrNotFound {
		t.Fatalf("unused Commissioni still there: %v", err)
	}
	if c, err := s.GetCategory(ctx, "bob", "bob-fees"); err != nil || c.SystemKey != nil || c.TransactionCount != 1 {
		t.Fatalf("used Commissioni: %+v %v", c, err)
	}
	want := map[string]string{"alice": "Investimenti (automatica)", "bob": "Investimenti"}
	for u, name := range want {
		list, err := s.ListCategories(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		var inv, fees *Category
		for i, c := range list {
			if c.SystemKey != nil && *c.SystemKey == ledger.KeyInvestments {
				inv = &list[i]
			}
			if c.SystemKey != nil && *c.SystemKey == ledger.KeyInvestmentFees {
				fees = &list[i]
			}
		}
		if inv == nil || inv.Name != name || inv.ParentID != nil || fees == nil || fees.ID != u+"-gestione" || fees.ParentID == nil || *fees.ParentID != inv.ID {
			t.Fatalf("%s: %+v %+v", u, inv, fees)
		}
	}
	if n := len(must(s.ListCategories(ctx, "alice"))); n != 4 { // and Cashback
		t.Fatalf("alice has %d categories", n)
	}
}

// TestCashbackAdopted: an installation older than issue #110 keeps the
// top-level category the user named Cashback, which becomes the system one
// with its movements; a Cashback that is a subcategory stays as it is, and
// the system one gets " (automatica)".
func TestCashbackAdopted(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	for _, u := range []string{"alice", "bob"} {
		rawUser(t, s, u)
	}
	mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon) VALUES
		('alice-cb', 'alice', 'cashback', 'cashback', '#123456', 'gift'),
		('bob-altro', 'bob', 'Entrate varie', 'entrate varie', '#123456', 'tag')`)
	mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon, parent_id) VALUES
		('bob-cb', 'bob', 'Cashback', 'cashback', '#123456', 'gift', 'bob-altro')`)
	rawAccount(t, s, "alice-card", "alice")
	mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, category_id, created_at, updated_at)
		VALUES ('t1', 'alice', 'alice-card', '2026-11-30', 500, 'alice-cb', 'x', 'x')`)
	if err := ensureAllSystemCategories(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if err := ensureAllSystemCategories(ctx, s.db); err != nil { // idempotent
		t.Fatal(err)
	}
	c := must(s.GetCategory(ctx, "alice", "alice-cb"))
	if c.SystemKey == nil || *c.SystemKey != ledger.KeyCashback || c.Name != "cashback" || c.Color != "#123456" || c.TransactionCount != 1 {
		t.Fatalf("alice: %+v", c)
	}
	if b := must(s.GetCategory(ctx, "bob", "bob-cb")); b.SystemKey != nil {
		t.Fatalf("bob's subcategory adopted: %+v", b)
	}
	id := must(categoryBySystemKey(ctx, s.db, "bob", ledger.KeyCashback))
	if b := must(s.GetCategory(ctx, "bob", id)); b.Name != "Cashback (automatica)" || b.ParentID != nil {
		t.Fatalf("bob: %+v", b)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// TestCashbackRoundedDownOnUpgrade: cashbacks stored rounded half up
// before issue #116 are computed again, rounded down; one that comes to
// nothing goes.
func TestCashbackRoundedDownOnUpgrade(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	rawUser(t, s, "alice")
	rawAccount(t, s, "card", "alice")
	mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, cashback_bp, cashback_account_id, created_at, updated_at) VALUES
		('e1', 'alice', 'card', '2026-11-29', -4990, 100, 'card', 'x', 'x'),
		('e2', 'alice', 'card', '2026-11-29', -50, 100, 'card', 'x', 'x')`)
	mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, cashback_of, created_at, updated_at) VALUES
		('c1', 'alice', 'card', '2026-11-29', 50, 'e1', 'x', 'x'),
		('c2', 'alice', 'card', '2026-11-29', 1, 'e2', 'x', 'x')`)
	mustExec(t, s, `DELETE FROM schema_migrations WHERE version = 8`)
	if _, err := migrate(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	var amount int64
	if err := s.db.QueryRow(`SELECT amount FROM transactions WHERE id = 'c1'`).Scan(&amount); err != nil || amount != 49 {
		t.Fatalf("c1 %d %v", amount, err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE id = 'c2'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("c2 left %d %v", n, err)
	}
}
