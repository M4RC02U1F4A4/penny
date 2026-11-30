package api

import (
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) account(name, kind, subtype string, opening int64) store.Account {
	c.ts.t.Helper()
	var acc store.Account
	c.must(http.MethodPost, "/accounts", map[string]any{
		"name": name, "kind": kind, "subtype": subtype, "opening_date": "2026-01-01", "opening_balance": opening,
	}, http.StatusCreated, &acc)
	return acc
}

// rawTransaction inserts a transaction behind the API's back, for tests
// that need history before the transactions endpoints exist.
func (ts *testServer) rawTransaction(userID, accountID, date string, amount int64) {
	ts.t.Helper()
	if _, err := ts.store.DB().Exec(`INSERT INTO transactions (id, user_id, account_id, date, amount, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'x', 'x')`, store.NewID(), userID, accountID, date, amount); err != nil {
		ts.t.Fatal(err)
	}
}

func TestAccountBalance(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 250000)
	ts.rawTransaction(alice.user.ID, acc.ID, "2026-11-29", -6412)
	ts.rawTransaction(alice.user.ID, acc.ID, "2026-12-15", -1000) // after today
	var got store.Account
	alice.must(http.MethodGet, "/accounts/"+acc.ID, nil, http.StatusOK, &got)
	if got.Balance != 243588 {
		t.Fatalf("balance %d", got.Balance)
	}
}

func TestDeleteAccountWithTransactions(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	ts.rawTransaction(alice.user.ID, acc.ID, "2026-11-29", -6412)
	alice.wantProblem(http.MethodDelete, "/accounts/"+acc.ID, nil, http.StatusConflict, "account_not_empty")
	alice.wantProblem(http.MethodPatch, "/accounts/"+acc.ID, map[string]any{"kind": "investment", "subtype": "brokerage"}, http.StatusUnprocessableEntity, "account_kind_locked")
	alice.must(http.MethodPatch, "/accounts/"+acc.ID, map[string]any{"archived": true}, http.StatusOK, nil)
}

func TestDeleteEmptyAccount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Contanti", "cash", "cash", 8500)
	alice.must(http.MethodDelete, "/accounts/"+acc.ID, nil, http.StatusNoContent, nil)
	alice.wantProblem(http.MethodGet, "/accounts/"+acc.ID, nil, http.StatusNotFound, codeNotFound)
}

func TestValuationOnCashAccount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.wantProblem(http.MethodPost, "/accounts/"+acc.ID+"/valuations", map[string]any{"date": "2026-11-27", "value": 100}, http.StatusUnprocessableEntity, "valuation_on_cash_account")
}

func TestValuations(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Portafoglio titoli", "investment", "brokerage", 1200000)
	path := "/accounts/" + acc.ID + "/valuations"
	var v store.Valuation
	alice.must(http.MethodPost, path, map[string]any{"date": "2026-10-31", "value": 2200000}, http.StatusCreated, &v)
	alice.wantProblem(http.MethodPost, path, map[string]any{"date": "2026-10-31", "value": 1}, http.StatusConflict, "valuation_date_taken")
	ts.rawTransaction(alice.user.ID, acc.ID, "2026-11-27", 40000)
	var got store.Account
	alice.must(http.MethodGet, "/accounts/"+acc.ID, nil, http.StatusOK, &got)
	if got.Balance != 2240000 || got.LastValuationDate == nil || got.LastValuationDate.String() != "2026-10-31" {
		t.Fatalf("value %d %v", got.Balance, got.LastValuationDate)
	}
	alice.must(http.MethodPatch, "/valuations/"+v.ID, map[string]any{"value": 2300000}, http.StatusOK, nil)
	var list struct{ Items []store.Valuation }
	alice.must(http.MethodGet, path, nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Value != 2300000 {
		t.Fatalf("list %+v", list.Items)
	}
	alice.must(http.MethodDelete, "/valuations/"+v.ID, nil, http.StatusNoContent, nil)
}

func TestArchivedHiddenByDefault(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.account("Conto corrente", "cash", "current", 0)
	old := alice.account("Conto vecchio", "cash", "current", 0)
	alice.must(http.MethodPatch, "/accounts/"+old.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	var list struct{ Items []store.Account }
	alice.must(http.MethodGet, "/accounts", nil, http.StatusOK, &list)
	if len(list.Items) != 1 {
		t.Fatalf("default list %d", len(list.Items))
	}
	alice.must(http.MethodGet, "/accounts?archived=true", nil, http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Fatalf("with archived %d", len(list.Items))
	}
}

func TestAccountValidation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	p := alice.wantProblem(http.MethodPost, "/accounts", map[string]any{
		"name": "Conto", "kind": "cash", "subtype": "brokerage", "color": "blue", "opening_balance": 1000000000001,
	}, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 3 {
		t.Fatalf("errors %+v", p.Errors)
	}
	alice.account("Conto corrente", "cash", "current", 0)
	alice.wantProblem(http.MethodPost, "/accounts", map[string]any{"name": "Conto corrente", "kind": "cash", "subtype": "current"}, http.StatusConflict, "name_taken")
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	alice.wantProblem(http.MethodPatch, "/accounts/"+card.ID, map[string]any{"name": "Conto corrente"}, http.StatusConflict, "name_taken")
	var got store.Account
	alice.must(http.MethodPatch, "/accounts/"+card.ID, map[string]any{"name": "Carta prepagata"}, http.StatusOK, &got)
	if got.Name != "Carta prepagata" {
		t.Fatalf("%+v", got)
	}
}

// Issue #103: account names are unique whatever the case, like categories.
func TestAccountNameTakenWhateverTheCase(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.wantProblem(http.MethodPost, "/accounts", map[string]any{"name": " conto CORRENTE ", "kind": "cash", "subtype": "current"}, http.StatusConflict, "name_taken")
	other := alice.account("Contanti", "cash", "cash", 0)
	alice.wantProblem(http.MethodPatch, "/accounts/"+other.ID, map[string]any{"name": "CONTO CORRENTE"}, http.StatusConflict, "name_taken")
	// Changing only the case of its own name is fine.
	alice.must(http.MethodPatch, "/accounts/"+acc.ID, map[string]any{"name": "Conto Corrente"}, http.StatusOK, nil)
	// Bob has his own names.
	bob := ts.register("bob")
	bob.account("conto corrente", "cash", "current", 0)
}
