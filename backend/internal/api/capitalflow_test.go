package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func TestCapitalFlowOnlyOnInvestments(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	fondo := alice.account("Fondo pensione", "investment", "pension", 0)

	tr := alice.transaction(map[string]any{"account_id": fondo.ID, "date": "2026-11-10", "amount": 20000, "capital_flow": true})
	if !tr.CapitalFlow || tr.Kind != store.KindIncome {
		t.Fatalf("%+v", tr)
	}
	if plain := alice.transaction(map[string]any{"account_id": fondo.ID, "date": "2026-11-11", "amount": 500}); plain.CapitalFlow {
		t.Fatal("capital flow by default")
	}
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-11-10", "amount": 20000, "capital_flow": true},
		http.StatusUnprocessableEntity, "capital_flow_on_cash_account")

	// In a batch the refusal names its line, and nothing is written.
	r := alice.do(http.MethodPost, "/transactions/batch", map[string]any{"items": []map[string]any{
		{"account_id": fondo.ID, "date": "2026-11-12", "amount": 20000, "capital_flow": true},
		{"account_id": conto.ID, "date": "2026-11-12", "amount": 20000, "capital_flow": true},
	}})
	p := r.problem()
	if r.status != http.StatusUnprocessableEntity || len(p.Errors) != 1 || p.Errors[0].Code != "capital_flow_on_cash_account" || *p.Errors[0].Line != 1 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	if n := alice.list("account=" + fondo.ID).Totals.Count; n != 2 {
		t.Fatalf("batch wrote %d", n)
	}
	var res struct{ Items []store.BatchResult }
	alice.must(http.MethodPost, "/transactions/batch", map[string]any{"items": []map[string]any{
		{"account_id": fondo.ID, "date": "2026-11-12", "amount": -5000, "capital_flow": true},
	}}, http.StatusOK, &res)
	var got store.Transaction
	alice.must(http.MethodGet, "/transactions/"+res.Items[0].ID, nil, http.StatusOK, &got)
	if !got.CapitalFlow || got.Kind != store.KindExpense {
		t.Fatalf("%+v", got)
	}

	// Moving a capital flow to a cash account is refused too.
	alice.wantProblem(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"account_id": conto.ID},
		http.StatusUnprocessableEntity, "capital_flow_on_cash_account")
	// Transfer legs change only through their transfer.
	x := alice.transfer(map[string]any{"from_account_id": conto.ID, "to_account_id": fondo.ID, "date": "2026-11-13", "amount": 1000})
	alice.wantProblem(http.MethodPatch, "/transactions/"+x.LegIDs[1], map[string]any{"capital_flow": true}, http.StatusConflict, "transfer_leg_read_only")
}

// A movement recorded on the fund before capital flows existed is gain; a
// PATCH turns it into money paid in without deleting it, and back.
func TestPatchConvertsToCapitalFlow(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	fondo := alice.account("Fondo pensione", "investment", "pension", 1000000)
	previdenza := alice.category("Previdenza", "")
	tr := alice.transaction(map[string]any{"account_id": fondo.ID, "date": "2026-07-01", "amount": 100000, "category_id": previdenza.ID})
	alice.must(http.MethodPost, "/accounts/"+fondo.ID+"/valuations", map[string]any{"date": "2026-11-30", "value": 1150000}, http.StatusCreated, nil)

	returns := func() report.TotalReturn {
		var inv struct{ Items []report.AccountReturn }
		alice.must(http.MethodGet, "/reports/investments", nil, http.StatusOK, &inv)
		return inv.Items[0].Total
	}
	income := func() int64 {
		var sum struct{ Summary report.Summary }
		alice.must(http.MethodGet, "/reports/summary?from=2026-07-01&to=2026-07-31", nil, http.StatusOK, &sum)
		return sum.Summary.Income
	}
	if tot := returns(); tot.NetPaidIn != 1000000 || tot.Gain != 150000 || income() != 0 {
		t.Fatalf("before %+v", tot)
	}

	var got store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"capital_flow": true}, http.StatusOK, &got)
	if !got.CapitalFlow || got.ID != tr.ID || got.Amount != 100000 || *got.CategoryID != previdenza.ID {
		t.Fatalf("%+v", got)
	}
	if tot := returns(); tot.NetPaidIn != 1100000 || tot.Gain != 50000 || tot.Value != 1150000 || income() != 100000 {
		t.Fatalf("after %+v", tot)
	}
	if p := alice.list("kind=income"); p.Totals.Count != 1 || p.Totals.Income != 100000 {
		t.Fatalf("list %+v", p.Totals)
	}

	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"capital_flow": false}, http.StatusOK, &got)
	if got.CapitalFlow || returns().Gain != 150000 {
		t.Fatalf("back %+v", got)
	}
}

func TestCapitalFlowRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	fondo := alice.account("Fondo pensione", "investment", "pension", 0)
	alice.transaction(map[string]any{"account_id": fondo.ID, "date": "2026-11-10", "amount": 20000, "capital_flow": true})
	alice.transaction(map[string]any{"account_id": fondo.ID, "date": "2026-11-11", "amount": 500})
	doc := exportOf(t, alice)
	if len(doc.Transactions) != 2 || !doc.Transactions[0].CapitalFlow || doc.Transactions[1].CapitalFlow {
		t.Fatalf("%+v", doc.Transactions)
	}
	// Written only when true, so a document without capital flows reads
	// as one from before them.
	raw, _ := json.Marshal(doc.Transactions[1])
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if _, ok := m["capital_flow"]; ok {
		t.Fatalf("false written: %s", raw)
	}

	bob := ts.register("bob")
	b, _ := json.Marshal(doc)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", 1
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	again := exportOf(t, bob)
	if !again.Transactions[0].CapitalFlow || again.Transactions[1].CapitalFlow {
		t.Fatalf("%+v", again.Transactions)
	}

	// An imported capital flow on a cash account is refused.
	conto := ts.register("carol")
	asMap["accounts"].([]any)[0].(map[string]any)["kind"] = "cash"
	asMap["accounts"].([]any)[0].(map[string]any)["subtype"] = "current"
	r := conto.do(http.MethodPost, "/import", asMap)
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", r.status, r.body)
	}
}

func TestCapitalFlowOtherUsersIDs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	bobFondo := bob.account("Fondo pensione", "investment", "pension", 0)
	bobTr := bob.transaction(map[string]any{"account_id": bobFondo.ID, "date": "2026-11-10", "amount": 20000})
	alice.wantProblem(http.MethodPatch, "/transactions/"+bobTr.ID, map[string]any{"capital_flow": true}, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": bobFondo.ID, "date": "2026-11-10", "amount": 20000, "capital_flow": true},
		http.StatusNotFound, codeNotFound)
	var got store.Transaction
	bob.must(http.MethodGet, "/transactions/"+bobTr.ID, nil, http.StatusOK, &got)
	if got.CapitalFlow {
		t.Fatal("bob's movement changed")
	}
}
