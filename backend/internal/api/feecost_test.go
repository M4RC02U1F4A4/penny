package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func TestManagementCostOnCashAccount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	titoli := alice.account("Portafoglio titoli", "investment", "brokerage", 100000)
	gestione := alice.systemCategory(ledger.KeyInvestmentFees).ID

	tr := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420, "description": "Canone deposito titoli",
		"fee_cost_account_id": titoli.ID})
	if tr.FeeCostAccountID == nil || *tr.FeeCostAccountID != titoli.ID || tr.CategoryID == nil || *tr.CategoryID != gestione || tr.NeedsReview {
		t.Fatalf("%+v", tr)
	}
	// Naming the category it will have anyway is fine.
	alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-07-31", "amount": -1000, "fee_cost_account_id": titoli.ID, "category_id": gestione})

	var inv struct{ Items []report.AccountReturn }
	alice.must(http.MethodGet, "/reports/investments", nil, http.StatusOK, &inv)
	if inv.Items[0].Total.Fees != 4420 || inv.Items[0].Total.Gain != 0 {
		t.Fatalf("%+v", inv.Items[0].Total)
	}
	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary?from=2026-01-01&to=2026-12-31", nil, http.StatusOK, &sum)
	if sum.Summary.Expenses != 0 || sum.Summary.InvestmentFees != 4420 {
		t.Fatalf("%+v", sum.Summary)
	}
	if p := alice.list("kind=expense&from=2026-01-01&to=2026-12-31"); p.Totals.Count != 0 {
		t.Fatalf("listed as expense: %+v", p.Totals)
	}

	// The cost account stays while a transaction names it.
	alice.wantProblem(http.MethodDelete, "/accounts/"+titoli.ID, nil, http.StatusConflict, "account_in_use")
	empty := alice.account("Conto deposito", "investment", "deposit", 0)
	alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-07-31", "amount": -100, "fee_cost_account_id": empty.ID})
	alice.wantProblem(http.MethodPatch, "/accounts/"+empty.ID, map[string]any{"kind": "cash", "subtype": "current"}, http.StatusUnprocessableEntity, "account_kind_locked")
}

func TestManagementCostRefusals(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	titoli := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	banca := alice.category("Banca", "")
	gestione := alice.systemCategory(ledger.KeyInvestmentFees).ID
	body := func(account, cost string) map[string]any {
		return map[string]any{"account_id": account, "date": "2026-06-30", "amount": -3420, "fee_cost_account_id": cost}
	}

	alice.wantProblem(http.MethodPost, "/transactions", body(titoli.ID, titoli.ID), http.StatusUnprocessableEntity, "fee_cost_on_investment_account")
	alice.wantProblem(http.MethodPost, "/transactions", body(conto.ID, carta.ID), http.StatusUnprocessableEntity, "fee_cost_not_investment")
	b := body(conto.ID, titoli.ID)
	b["category_id"] = banca.ID
	alice.wantProblem(http.MethodPost, "/transactions", b, http.StatusUnprocessableEntity, "category_not_assignable")
	// Without a cost account the category stays the server's.
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420, "category_id": gestione},
		http.StatusUnprocessableEntity, "category_not_assignable")
	r := alice.do(http.MethodPost, "/transactions/batch", map[string]any{"items": []map[string]any{body(conto.ID, titoli.ID), body(conto.ID, carta.ID)}})
	if p := r.problem(); r.status != http.StatusUnprocessableEntity || p.Errors[0].Code != "fee_cost_not_investment" || *p.Errors[0].Line != 1 {
		t.Fatalf("%d %s", r.status, r.body)
	}

	// Moving a management cost to an investment account is refused too.
	tr := alice.transaction(body(conto.ID, titoli.ID))
	alice.wantProblem(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"account_id": titoli.ID}, http.StatusUnprocessableEntity, "fee_cost_on_investment_account")
	alice.wantProblem(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"category_id": banca.ID}, http.StatusUnprocessableEntity, "category_not_assignable")
}

// An expense recorded in an ordinary category becomes a management cost
// through PATCH, and back.
func TestPatchManagementCost(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	titoli := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	banca := alice.category("Banca", "")
	gestione := alice.systemCategory(ledger.KeyInvestmentFees).ID
	tr := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420, "category_id": banca.ID})

	var got store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"fee_cost_account_id": titoli.ID}, http.StatusOK, &got)
	if *got.CategoryID != gestione || *got.FeeCostAccountID != titoli.ID {
		t.Fatalf("%+v", got)
	}
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"note": "addebito annuale"}, http.StatusOK, &got)
	if *got.CategoryID != gestione || got.Note != "addebito annuale" {
		t.Fatalf("%+v", got)
	}
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"fee_cost_account_id": nil}, http.StatusOK, &got)
	if got.CategoryID != nil || got.FeeCostAccountID != nil {
		t.Fatalf("cleared %+v", got)
	}
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"fee_cost_account_id": titoli.ID}, http.StatusOK, &got)
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"fee_cost_account_id": nil, "category_id": banca.ID}, http.StatusOK, &got)
	if *got.CategoryID != banca.ID || got.FeeCostAccountID != nil {
		t.Fatalf("back %+v", got)
	}
}

func TestManagementCostRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	titoli := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420, "fee_cost_account_id": titoli.ID})
	alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-07-01", "amount": -500})
	doc := exportOf(t, alice)
	if doc.Transactions[0].FeeCostAccountKey == nil || doc.Transactions[1].FeeCostAccountKey != nil {
		t.Fatalf("%+v", doc.Transactions)
	}
	raw, _ := json.Marshal(doc.Transactions[1])
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if _, ok := m["fee_cost_account_key"]; ok {
		t.Fatalf("null written: %s", raw)
	}
	bob := ts.register("bob")
	b, _ := json.Marshal(doc)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", 1
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	again := exportOf(t, bob)
	x, _ := json.Marshal(doc.Transactions)
	y, _ := json.Marshal(again.Transactions)
	if string(x) != string(y) {
		t.Fatalf("round trip differs:\n%s\n%s", x, y)
	}
}

func TestManagementCostOtherUsersIDs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	bobTitoli := bob.account("Portafoglio titoli", "investment", "brokerage", 0)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420, "fee_cost_account_id": bobTitoli.ID},
		http.StatusNotFound, codeNotFound)
	tr := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-06-30", "amount": -3420})
	alice.wantProblem(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"fee_cost_account_id": bobTitoli.ID}, http.StatusNotFound, codeNotFound)
	// bob's account is not in use by alice's movement.
	bob.must(http.MethodDelete, "/accounts/"+bobTitoli.ID, nil, http.StatusNoContent, nil)
}
