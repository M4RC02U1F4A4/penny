package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) budget(body map[string]any) store.Budget {
	c.ts.t.Helper()
	var b store.Budget
	c.must(http.MethodPost, "/budgets", body, http.StatusCreated, &b)
	return b
}

func (c *client) budgetReport(month string) []report.BudgetStatus {
	c.ts.t.Helper()
	var out struct {
		From, To string
		Items    []report.BudgetStatus
	}
	path := "/reports/budgets"
	if month != "" {
		path += "?month=" + month
	}
	c.must(http.MethodGet, path, nil, http.StatusOK, &out)
	return out.Items
}

func monthlyBody(categoryID, start string, amount int64) map[string]any {
	return map[string]any{"category_id": categoryID, "period": "month", "start": start, "carry": true,
		"amounts": []map[string]any{{"from": start, "amount": amount}}}
}

// Issue #135: a monthly budget on a parent counts its subcategories, and
// what is left carries to the next month.
func TestBudgetReportWithCarry(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-10", "amount": -30000, "category_id": spesa.ID})
	b := alice.budget(monthlyBody(cibo.ID, "2026-11-01", 40000))
	if b.CategoryID != cibo.ID || !b.Carry || len(b.Amounts) != 1 || b.Archived {
		t.Fatalf("created %+v", b)
	}
	nov := alice.budgetReport("")
	if len(nov) != 1 || nov[0].Spent != 30000 || nov[0].Left != 10000 || nov[0].Status != report.BudgetOnTrack {
		t.Fatalf("November %+v", nov)
	}
	if dec := alice.budgetReport("2026-12"); len(dec) != 0 {
		t.Fatalf("December is in the future: %+v", dec)
	}
	script := alice.tokenClient("read") // a session would expire
	ts.clock.Advance(18 * 24 * time.Hour)
	dec := script.budgetReport("2026-12")
	if len(dec) != 1 || dec[0].CarryIn != 10000 || dec[0].Available != 50000 || dec[0].Status != report.BudgetOnTrack {
		t.Fatalf("December %+v", dec)
	}
}

// The upcoming payments of a series count in the pace.
func TestBudgetReportUpcoming(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	abb := alice.category("Abbonamenti", "")
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1299, "description": "Musica", "start_date": "2026-12-22", "category_id": abb.ID})
	alice.budget(map[string]any{"category_id": abb.ID, "period": "month", "start": "2026-11-01", "carry": false,
		"amounts": []map[string]any{{"from": "2026-11-01", "amount": 6000}}})
	script := alice.tokenClient("read")
	ts.clock.Advance(18 * 24 * time.Hour)
	dec := script.budgetReport("2026-12")
	if len(dec) != 1 || dec[0].Upcoming != 1299 || len(dec[0].Due) != 1 || dec[0].Due[0].Description != "Musica" {
		t.Fatalf("got %+v", dec)
	}
}

func TestBudgetValidation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cibo := alice.category("Cibo", "")
	inv := alice.systemCategory("investments")
	bad := func(change func(map[string]any), status int, code string) {
		t.Helper()
		body := monthlyBody(cibo.ID, "2026-11-01", 40000)
		change(body)
		alice.wantProblem(http.MethodPost, "/budgets", body, status, code)
	}
	bad(func(b map[string]any) { b["category_id"] = inv.ID }, http.StatusUnprocessableEntity, "budget_system_category")
	bad(func(b map[string]any) { b["period"] = "week" }, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) { b["start"] = "2026-11-15" }, http.StatusUnprocessableEntity, "budget_start_invalid")
	bad(func(b map[string]any) { b["amounts"] = []map[string]any{} }, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) {
		b["amounts"] = []map[string]any{{"from": "2026-12-01", "amount": 100}}
	}, http.StatusUnprocessableEntity, "budget_amounts_invalid")
	bad(func(b map[string]any) {
		b["amounts"] = []map[string]any{{"from": "2026-11-01", "amount": 100}, {"from": "2026-12-15", "amount": 100}}
	}, http.StatusUnprocessableEntity, "budget_amounts_invalid")
	bad(func(b map[string]any) {
		b["amounts"] = []map[string]any{{"from": "2026-11-01", "amount": -1}}
	}, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) { b["period"] = "custom"; b["start"] = "2026-11-15" }, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) {
		b["period"], b["start"], b["end"] = "custom", "2026-11-15", "2026-11-14"
		b["amounts"] = []map[string]any{{"from": "2026-11-15", "amount": 100}}
	}, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) {
		b["period"], b["start"], b["end"] = "custom", "2026-01-01", "2031-06-01" // over five years
		b["amounts"] = []map[string]any{{"from": "2026-01-01", "amount": 100}}
	}, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) {
		b["start"] = "1800-01-01"
		b["amounts"] = []map[string]any{{"from": "1800-01-01", "amount": 100}}
	}, http.StatusUnprocessableEntity, codeValidationFailed)
	bad(func(b map[string]any) { b["category_id"] = "nope" }, http.StatusNotFound, codeNotFound)
}

// Issue #135: one live budget per category; an archived one, or a custom
// one that has ended, does not count.
func TestBudgetOneLivePerCategory(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	cibo := alice.category("Cibo", "")
	b := alice.budget(monthlyBody(cibo.ID, "2026-11-01", 40000))
	alice.wantProblem(http.MethodPost, "/budgets", monthlyBody(cibo.ID, "2026-12-01", 50000), http.StatusConflict, "budget_exists")
	var archived store.Budget
	alice.must(http.MethodPatch, "/budgets/"+b.ID, map[string]any{"archived": true}, http.StatusOK, &archived)
	if !archived.Archived || archived.ArchivedOn == nil || archived.ArchivedOn.String() != "2026-11-30" {
		t.Fatalf("archived %+v", archived)
	}
	b2 := alice.budget(monthlyBody(cibo.ID, "2026-12-01", 50000))
	alice.wantProblem(http.MethodPatch, "/budgets/"+b.ID, map[string]any{"archived": false}, http.StatusConflict, "budget_exists")
	alice.must(http.MethodDelete, "/budgets/"+b2.ID, nil, http.StatusNoContent, nil)
	alice.budget(map[string]any{"category_id": cibo.ID, "period": "custom", "start": "2026-11-01", "end": "2026-11-20",
		"amounts": []map[string]any{{"from": "2026-11-01", "amount": 100}}})
	alice.budget(monthlyBody(cibo.ID, "2026-12-01", 50000)) // the custom one has ended
	var list struct{ Items []store.Budget }
	alice.must(http.MethodGet, "/budgets", nil, http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Fatalf("live %+v", list.Items)
	}
	alice.must(http.MethodGet, "/budgets?archived=true", nil, http.StatusOK, &list)
	if len(list.Items) != 3 {
		t.Fatalf("with archived %+v", list.Items)
	}
}

func TestBudgetPatch(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cibo := alice.category("Cibo", "")
	svago := alice.category("Svago", "")
	b := alice.budget(monthlyBody(cibo.ID, "2026-11-01", 40000))
	for _, body := range []map[string]any{{"category_id": svago.ID}, {"period": "year"}, {"start": "2026-10-01"}} {
		alice.wantProblem(http.MethodPatch, "/budgets/"+b.ID, body, http.StatusUnprocessableEntity, "budget_fixed")
	}
	var got store.Budget
	alice.must(http.MethodPatch, "/budgets/"+b.ID, map[string]any{"carry": false, "amounts": []map[string]any{
		{"from": "2026-11-01", "amount": 40000}, {"from": "2026-12-01", "amount": 45000, "reset_carry": true}}}, http.StatusOK, &got)
	if got.Carry || len(got.Amounts) != 2 || got.Amounts[1].Amount != 45000 || !got.Amounts[1].ResetCarry {
		t.Fatalf("patched %+v", got)
	}
}

// Deleting a category deletes its budget, and its subcategories' too.
func TestBudgetGoesWithItsCategory(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	alice.budget(monthlyBody(cibo.ID, "2026-11-01", 40000))
	alice.budget(monthlyBody(spesa.ID, "2026-11-01", 20000))
	alice.must(http.MethodPost, "/categories/"+cibo.ID+"/delete", map[string]any{"move_to": nil}, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM budgets`); n != 0 {
		t.Fatalf("%d budgets left", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM budget_amounts`); n != 0 {
		t.Fatalf("%d amounts left", n)
	}
}

func TestBudgetsAreOwnedByTheirUser(t *testing.T) {
	ts := newTestServer(t)
	alice, bob := ts.register("alice"), ts.register("bob")
	b := alice.budget(monthlyBody(alice.category("Cibo", "").ID, "2026-11-01", 40000))
	bob.wantProblem(http.MethodPatch, "/budgets/"+b.ID, map[string]any{"carry": false}, http.StatusNotFound, codeNotFound)
	bob.wantProblem(http.MethodDelete, "/budgets/"+b.ID, nil, http.StatusNotFound, codeNotFound)
	if got := bob.budgetReport(""); len(got) != 0 {
		t.Fatalf("bob sees %+v", got)
	}
	bob.wantProblem(http.MethodPost, "/budgets", monthlyBody(alice.category("Svago", "").ID, "2026-11-01", 1), http.StatusNotFound, codeNotFound)
}

// Budgets travel in the export, archived ones with their date.
func TestBudgetsRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.account("Conto corrente", "cash", "current", 0)
	cibo := alice.category("Cibo", "")
	old := alice.budget(monthlyBody(cibo.ID, "2026-01-01", 30000))
	alice.must(http.MethodPatch, "/budgets/"+old.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	alice.budget(map[string]any{"category_id": cibo.ID, "period": "quarter", "start": "2026-10-01", "carry": true,
		"amounts": []map[string]any{{"from": "2026-10-01", "amount": 90000}, {"from": "2027-01-01", "amount": 95000, "reset_carry": true}}})
	first := exportOf(t, alice)
	if len(first.Budgets) != 2 || first.Budgets[0].ArchivedOn == nil || len(first.Budgets[1].Amounts) != 2 {
		t.Fatalf("exported %+v", first.Budgets)
	}
	bob := ts.register("bob")
	bob.must(http.MethodPost, "/import", first, http.StatusOK, nil)
	second := exportOf(t, bob)
	x, _ := json.Marshal(first)
	y, _ := json.Marshal(second)
	if string(x) != string(y) {
		t.Fatalf("round trip differs:\n%s\n%s", x, y)
	}
}

// Issue #138: a suggestion for a new budget, and the history of one.
func TestBudgetSuggestionAndHistory(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cibo := alice.category("Cibo", "")
	for _, m := range []string{"05", "06", "07", "08", "09", "10"} {
		alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-" + m + "-10", "amount": -41000, "category_id": cibo.ID})
	}
	var sug struct {
		Suggestion *report.Suggestion `json:"suggestion"`
	}
	alice.must(http.MethodGet, "/reports/budgets/suggestion?category="+cibo.ID+"&period=month", nil, http.StatusOK, &sug)
	if sug.Suggestion == nil || sug.Suggestion.Average != 41000 || sug.Suggestion.Suggested != 41000 || len(sug.Suggestion.Periods) != 6 {
		t.Fatalf("suggestion %+v", sug.Suggestion)
	}
	alice.wantProblem(http.MethodGet, "/reports/budgets/suggestion?category="+cibo.ID+"&period=week", nil, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodGet, "/reports/budgets/suggestion?category=nope&period=month", nil, http.StatusNotFound, codeNotFound)
	b := alice.budget(monthlyBody(cibo.ID, "2026-09-01", 40000))
	var hist struct{ Items []report.BudgetStatus }
	alice.must(http.MethodGet, "/budgets/"+b.ID+"/history", nil, http.StatusOK, &hist)
	if len(hist.Items) != 3 || hist.Items[0].From.String() != "2026-09-01" || hist.Items[1].CarryIn != -1000 {
		t.Fatalf("history %+v", hist.Items)
	}
	alice.must(http.MethodGet, "/budgets/"+b.ID+"/history?periods=1", nil, http.StatusOK, &hist)
	if len(hist.Items) != 1 || hist.Items[0].From.String() != "2026-11-01" {
		t.Fatalf("one period %+v", hist.Items)
	}
}

// Issue #224: the fee of a transfer posted by a series is recurring like
// its other legs, for the budget pace (a known payment, not extrapolated)
// and for the movements report's origin filter.
func TestRecurringTransferFeeIsRecurring(t *testing.T) {
	ts := newTestServer(t)
	ts.clock.Advance(48 * time.Hour) // 2026-12-02, the second of 31 days
	alice := ts.register("alice")
	corrente := alice.account("Conto corrente", "cash", "current", 0)
	risparmio := alice.account("Conto risparmio", "cash", "savings", 0)
	banca := alice.category("Banca", "")
	alice.series(map[string]any{"kind": "transfer", "account_id": corrente.ID, "to_account_id": risparmio.ID, "amount": 20000, "fee": 100,
		"start_date": "2026-12-02", "note": "Risparmio"})
	var page store.TransferPage
	alice.must(http.MethodGet, "/transfers", nil, http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].Fee != 100 {
		t.Fatalf("transfers %+v", page.Items)
	}
	alice.must(http.MethodPatch, "/transfers/"+page.Items[0].ID, map[string]any{"fee_category_id": banca.ID}, http.StatusOK, nil)
	alice.budget(monthlyBody(banca.ID, "2026-12-01", 500))

	got := alice.budgetReport("")
	if len(got) != 1 || got[0].Spent != 100 || got[0].Projected == nil || *got[0].Projected != 100 || got[0].Status != report.BudgetOnTrack {
		t.Fatalf("budget %+v", got)
	}
	var r report.MovementReport
	alice.must(http.MethodGet, "/reports/movements?from=2026-12-01&to=2026-12-31&origin=recurring", nil, http.StatusOK, &r)
	if r.Total != 100 || r.Count != 1 {
		t.Fatalf("recurring %+v", r)
	}
	alice.must(http.MethodGet, "/reports/movements?from=2026-12-01&to=2026-12-31&origin=manual", nil, http.StatusOK, &r)
	if r.Total != 0 || r.Count != 0 {
		t.Fatalf("manual %+v", r)
	}
}

// Issue #244: what a series on an archived account would post is not
// expected in a budget either.
func TestBudgetUpcomingLeavesOutArchivedAccounts(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	casa := alice.category("Casa", "")
	alice.budget(monthlyBody(casa.ID, "2026-12-01", 50000))
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -8000, "category_id": casa.ID, "start_date": "2026-12-20"})
	ts.clock.Advance(24 * time.Hour) // 2026-12-01
	if r := alice.budgetReport("2026-12"); len(r) != 1 || r[0].Upcoming != 8000 {
		t.Fatalf("report %+v", r)
	}
	alice.must(http.MethodPatch, "/accounts/"+acc.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	if r := alice.budgetReport("2026-12"); len(r) != 1 || r[0].Upcoming != 0 {
		t.Fatalf("report %+v", r)
	}
}
