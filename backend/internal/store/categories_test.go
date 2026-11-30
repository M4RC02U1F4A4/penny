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
	if n := len(must(s.ListCategories(ctx, "alice"))); n != 3 {
		t.Fatalf("alice has %d categories", n)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
