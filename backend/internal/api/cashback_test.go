package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) tx(id string) store.Transaction {
	c.ts.t.Helper()
	var t store.Transaction
	c.must(http.MethodGet, "/transactions/"+id, nil, http.StatusOK, &t)
	return t
}

func TestCashbackLinkedToItsExpense(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	fondo := alice.account("Fondo pensione", "investment", "pension", 0)
	conto := alice.account("Conto corrente", "cash", "current", 0)
	cashback := alice.systemCategory(ledger.KeyCashback).ID

	spesa := alice.transaction(map[string]any{"account_id": carta.ID, "date": "2026-11-25", "amount": -6258, "description": "Supermercato",
		"cashback_bp": 100, "cashback_account_id": fondo.ID})
	if spesa.CashbackTransactionID == nil || *spesa.CashbackBP != 100 {
		t.Fatalf("%+v", spesa)
	}
	cb := alice.tx(*spesa.CashbackTransactionID)
	if cb.Amount != 62 || *cb.AccountID != fondo.ID || !cb.CapitalFlow || *cb.CategoryID != cashback || cb.Date != spesa.Date || *cb.CashbackOf != spesa.ID || cb.NeedsReview {
		t.Fatalf("cashback %+v", cb)
	}

	// It follows its expense: amount, date, percentage, account.
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"amount": -8000, "date": "2026-11-26"}, http.StatusOK, nil)
	if cb = alice.tx(cb.ID); cb.Amount != 80 || cb.Date.String() != "2026-11-26" {
		t.Fatalf("after amount %+v", cb)
	}
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_bp": 150, "cashback_account_id": conto.ID}, http.StatusOK, nil)
	if cb = alice.tx(cb.ID); cb.Amount != 120 || *cb.AccountID != conto.ID || cb.CapitalFlow {
		t.Fatalf("to a cash account %+v", cb)
	}

	// Read-only on its own.
	alice.wantProblem(http.MethodPatch, "/transactions/"+cb.ID, map[string]any{"amount": 500}, http.StatusConflict, "cashback_read_only")
	alice.wantProblem(http.MethodDelete, "/transactions/"+cb.ID, nil, http.StatusConflict, "cashback_read_only")

	// The cashback is income in Cashback; the destination account cannot
	// go while the expense names it.
	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &sum)
	if sum.Summary.Income != 120 || sum.Summary.Expenses != 8000 {
		t.Fatalf("%+v", sum.Summary)
	}

	// Taken off, then the expense deleted with a cashback on.
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_bp": nil}, http.StatusOK, nil)
	if got := alice.tx(spesa.ID); got.CashbackBP != nil || got.CashbackAccountID != nil || got.CashbackTransactionID != nil {
		t.Fatalf("taken off %+v", got)
	}
	alice.wantProblem(http.MethodGet, "/transactions/"+cb.ID, nil, http.StatusNotFound, codeNotFound)
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_bp": 100, "cashback_account_id": fondo.ID}, http.StatusOK, nil)
	alice.wantProblem(http.MethodDelete, "/accounts/"+fondo.ID, nil, http.StatusConflict, "account_not_empty")
	alice.must(http.MethodDelete, "/transactions/"+spesa.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, alice.user.ID); n != 0 {
		t.Fatalf("%d transactions left", n)
	}
}

// A cashback can come in later than its expense (issue #186): with
// cashback_date it takes that day, without it the expense's.
func TestCashbackDate(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	conto := alice.account("Conto corrente", "cash", "current", 0)

	spesa := alice.transaction(map[string]any{"account_id": carta.ID, "date": "2026-11-10", "amount": -10000, "description": "Supermercato",
		"cashback_bp": 100, "cashback_account_id": conto.ID, "cashback_date": "2026-12-05"})
	if spesa.CashbackDate == nil || spesa.CashbackDate.String() != "2026-12-05" {
		t.Fatalf("expense %+v", spesa)
	}
	cb := alice.tx(*spesa.CashbackTransactionID)
	if cb.Date.String() != "2026-12-05" || cb.Amount != 100 {
		t.Fatalf("cashback %+v", cb)
	}
	// It counts on the day it comes in.
	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &sum)
	if sum.Summary.Income != 0 {
		t.Fatalf("november %+v", sum.Summary)
	}
	alice.must(http.MethodGet, "/reports/summary?from=2026-12-01&to=2026-12-31", nil, http.StatusOK, &sum)
	if sum.Summary.Income != 100 {
		t.Fatalf("december %+v", sum.Summary)
	}

	// Moving the expense keeps the cashback's own day.
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"date": "2026-11-12"}, http.StatusOK, nil)
	if cb = alice.tx(cb.ID); cb.Date.String() != "2026-12-05" {
		t.Fatalf("after moving %+v", cb)
	}
	// Not before the expense, on either side.
	alice.wantProblem(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_date": "2026-11-11"}, http.StatusUnprocessableEntity, "cashback_before_expense")
	alice.wantProblem(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"date": "2026-12-06"}, http.StatusUnprocessableEntity, "cashback_before_expense")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": carta.ID, "date": "2026-11-10", "amount": -500,
		"cashback_bp": 100, "cashback_account_id": conto.ID, "cashback_date": "2026-11-09"}, http.StatusUnprocessableEntity, "cashback_before_expense")

	// Emptied, it goes back to the expense's day.
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_date": nil}, http.StatusOK, nil)
	if cb = alice.tx(cb.ID); cb.Date.String() != "2026-11-12" {
		t.Fatalf("emptied %+v", cb)
	}
	// Taken off with the cashback.
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_date": "2026-12-01"}, http.StatusOK, nil)
	alice.must(http.MethodPatch, "/transactions/"+spesa.ID, map[string]any{"cashback_bp": nil}, http.StatusOK, nil)
	if got := alice.tx(spesa.ID); got.CashbackDate != nil {
		t.Fatalf("taken off %+v", got)
	}
}

func TestCashbackRules(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	fondo := alice.account("Fondo pensione", "investment", "pension", 0)
	body := func(account string, amount int64, bp any, to any) map[string]any {
		return map[string]any{"account_id": account, "date": "2026-11-25", "amount": amount, "cashback_bp": bp, "cashback_account_id": to}
	}
	alice.wantProblem(http.MethodPost, "/transactions", body(carta.ID, 6258, 100, fondo.ID), http.StatusUnprocessableEntity, "cashback_not_expense")
	alice.wantProblem(http.MethodPost, "/transactions", body(fondo.ID, -6258, 100, carta.ID), http.StatusUnprocessableEntity, "cashback_not_expense")
	alice.wantProblem(http.MethodPost, "/transactions", body(carta.ID, -6258, 100, nil), http.StatusUnprocessableEntity, "cashback_account_required")
	alice.wantProblem(http.MethodPost, "/transactions", body(carta.ID, -6258, 0, fondo.ID), http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/transactions", body(carta.ID, -6258, 10001, fondo.ID), http.StatusUnprocessableEntity, codeValidationFailed)

	// Rounded to nothing: no transaction, the expense keeps its cashback.
	small := alice.transaction(body(carta.ID, -40, 100, carta.ID))
	if small.CashbackBP == nil || small.CashbackTransactionID != nil {
		t.Fatalf("%+v", small)
	}
	// Rounded down, as banks credit it: 49,90 € at 1 % is 0,49 €.
	half := alice.transaction(body(carta.ID, -4990, 100, carta.ID))
	if alice.tx(*half.CashbackTransactionID).Amount != 49 {
		t.Fatal("not rounded down")
	}
	// An expense turned into income loses nothing silently: refused.
	alice.wantProblem(http.MethodPatch, "/transactions/"+half.ID, map[string]any{"amount": 4990}, http.StatusUnprocessableEntity, "cashback_not_expense")

	// Cashback stays assignable by hand.
	alice.transaction(map[string]any{"account_id": carta.ID, "date": "2026-11-30", "amount": 1200, "category_id": alice.systemCategory(ledger.KeyCashback).ID})

	// The last expense with cashback of an account gives the defaults.
	if p := alice.list("account=" + carta.ID + "&cashback=true&limit=1"); len(p.Items) != 1 || p.Items[0].ID != half.ID {
		t.Fatalf("%+v", p.Items)
	}
	alice.wantProblem(http.MethodGet, "/transactions?cashback=forse", nil, http.StatusUnprocessableEntity, codeValidationFailed)
}

func TestCashbackRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	fondo := alice.account("Fondo pensione", "investment", "pension", 0)
	alice.transaction(map[string]any{"account_id": carta.ID, "date": "2026-11-25", "amount": -6258, "cashback_bp": 100, "cashback_account_id": fondo.ID,
		"cashback_date": "2026-12-03"})
	doc := exportOf(t, alice)
	if len(doc.Transactions) != 1 || *doc.Transactions[0].CashbackBP != 100 || doc.Transactions[0].CashbackAccountKey == nil ||
		doc.Transactions[0].CashbackDate == nil || doc.Transactions[0].CashbackDate.String() != "2026-12-03" {
		t.Fatalf("%+v", doc.Transactions)
	}
	bob := ts.register("bob")
	b, _ := json.Marshal(doc)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", 1
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND cashback_of IS NOT NULL AND amount = 62 AND capital_flow = 1 AND date = '2026-12-03'`, bob.user.ID); n != 1 {
		t.Fatalf("linked cashback %d", n)
	}
	again := exportOf(t, bob)
	x, _ := json.Marshal(doc.Transactions)
	y, _ := json.Marshal(again.Transactions)
	if string(x) != string(y) {
		t.Fatalf("round trip differs:\n%s\n%s", x, y)
	}

	// A document from before Cashback was a system category: its top-level
	// Cashback becomes the system one.
	carol := ts.register("carol")
	asMap["categories"] = []any{map[string]any{"key": "c1", "name": "Cashback", "color": "#123456", "icon": "gift", "parent_key": nil, "system_key": nil, "sort_order": 0}}
	asMap["transactions"] = []any{map[string]any{"key": "t1", "account_key": doc.Transactions[0].AccountKey, "date": "2026-11-30", "amount": 1200, "category_key": "c1"}}
	carol.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	cb := carol.systemCategory(ledger.KeyCashback)
	if cb.Name != "Cashback" || cb.Color != "#123456" || cb.TransactionCount != 1 {
		t.Fatalf("%+v", cb)
	}

	// A dangling account key is a field error, not a 404.
	dave := ts.register("dave")
	asMap["transactions"] = []any{map[string]any{"key": "t1", "account_key": doc.Transactions[0].AccountKey, "date": "2026-11-30", "amount": -1200,
		"cashback_bp": 100, "cashback_account_key": "nessuno"}}
	r := dave.do(http.MethodPost, "/import", asMap)
	if r.status != http.StatusUnprocessableEntity || r.problem().Code != codeValidationFailed {
		t.Fatalf("%d %s", r.status, r.body)
	}
}

func TestCashbackOtherUsersIDs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	bobFondo := bob.account("Fondo pensione", "investment", "pension", 0)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": carta.ID, "date": "2026-11-25", "amount": -6258,
		"cashback_bp": 100, "cashback_account_id": bobFondo.ID}, http.StatusNotFound, codeNotFound)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, bob.user.ID); n != 0 {
		t.Fatal("bob got a transaction")
	}
}
