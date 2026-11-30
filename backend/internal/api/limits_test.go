package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// fill inserts rows behind the API's back until the user has n of them:
// row(i) is the INSERT's arguments after the id and the user id.
func (ts *testServer) fill(userID, table, query string, n int, row func(i int) []any) {
	ts.t.Helper()
	have := ts.count(`SELECT COUNT(*) FROM `+table+` WHERE user_id = $1`, userID)
	tx, err := ts.store.DB().Begin()
	if err != nil {
		ts.t.Fatal(err)
	}
	for i := have; i < n; i++ {
		args := append([]any{store.NewID(), userID}, row(i)...)
		if _, err := tx.Exec(query, args...); err != nil {
			ts.t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		ts.t.Fatal(err)
	}
}

// Issue #79: generous per-user caps.
func TestPerUserLimits(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	uid := alice.user.ID
	acc := alice.account("Conto corrente", "cash", "current", 0)

	ts.fill(uid, "accounts", `INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, created_at)
		VALUES ($1, $2, $3, 'cash', 'current', '#2563eb', 'wallet', '2026-01-01', 'x')`, limits.Accounts, func(i int) []any { return []any{fmt.Sprint("Conto ", i)} })
	alice.wantProblem(http.MethodPost, "/accounts", map[string]any{"name": "Uno di troppo", "kind": "cash", "subtype": "current"}, http.StatusConflict, "limit_reached")

	ts.fill(uid, "categories", `INSERT INTO categories (id, user_id, name, name_key, color, icon) VALUES ($1, $2, $3, $3, '#64748b', 'tag')`,
		limits.Categories, func(i int) []any { return []any{fmt.Sprint("categoria ", i)} })
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "Una di troppo"}, http.StatusConflict, "limit_reached")

	ts.fill(uid, "merchants", `INSERT INTO merchants (id, user_id, name, name_key, created_at) VALUES ($1, $2, $3, $3, 'x')`,
		limits.Merchants, func(i int) []any { return []any{fmt.Sprint("esercente ", i)} })
	alice.wantProblem(http.MethodPost, "/merchants", map[string]any{"name": "Supermercato"}, http.StatusConflict, "limit_reached")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-30", "amount": -100, "merchant": "Supermercato"},
		http.StatusConflict, "limit_reached")
	// A merchant that exists is still found by name.
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-30", "amount": -100, "merchant": "esercente 7"})
	p := alice.wantProblem(http.MethodPost, "/transactions/batch", map[string]any{"items": []map[string]any{
		{"account_id": acc.ID, "date": "2026-11-30", "amount": -100, "merchant": "Supermercato"},
	}}, http.StatusUnprocessableEntity, codeValidationFailed)
	if p.Errors[0].Code != "limit_reached" {
		t.Fatalf("%+v", p.Errors)
	}

	ts.fill(uid, "series", `INSERT INTO series (id, user_id, kind, account_id, amount, every_n, unit, anchor_date, start_date, created_on, created_at, updated_at)
		VALUES ($1, $2, 'transaction', $3, -100, 1, 'month', '2027-01-01', '2027-01-01', '2026-11-30', 'x', 'x')`,
		limits.Series, func(int) []any { return []any{acc.ID} })
	alice.wantProblem(http.MethodPost, "/recurring", map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2027-01-01"},
		http.StatusConflict, "limit_reached")

	ts.fill(uid, "api_tokens", `INSERT INTO api_tokens (id, user_id, name, scope, token_hash, hint, created_at) VALUES ($1, $2, 'script', 'read', $3, 'x', 'x')`,
		limits.Tokens, func(i int) []any { return []any{fmt.Sprint("hash-", i)} })
	alice.wantProblem(http.MethodPost, "/tokens", map[string]any{"name": "Uno di troppo", "scope": "read"}, http.StatusConflict, "limit_reached")
}

// Issue #79: the import counts the system categories too.
func TestImportRespectsCategoryLimit(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	// The document carries as many ordinary categories as the cap: with
	// the user's two system ones that is two too many. Its own system
	// categories go, and the fee categories that point at them.
	var ordinary []any
	for _, c := range doc["categories"].([]any) {
		if c.(map[string]any)["system_key"] == nil {
			ordinary = append(ordinary, c)
		}
	}
	for i := len(ordinary); i < limits.Categories; i++ {
		ordinary = append(ordinary, map[string]any{"key": fmt.Sprint("more-", i), "name": fmt.Sprint("Altra ", i), "color": "#64748b", "icon": "tag"})
	}
	doc["categories"] = ordinary
	for _, tr := range doc["transfers"].([]any) {
		tr.(map[string]any)["fee_category_key"] = nil
	}
	p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "categories" || p.Errors[0].Code != "limit_reached" {
		t.Fatalf("%+v", p.Errors)
	}
}
