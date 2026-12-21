package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) transfer(body map[string]any) store.Transfer {
	c.ts.t.Helper()
	var t store.Transfer
	c.must(http.MethodPost, "/transfers", body, http.StatusCreated, &t)
	return t
}

type legRow struct {
	account, leg string
	amount       int64
	category     *string
}

func (ts *testServer) legs(transferID string) []legRow {
	ts.t.Helper()
	rows, err := ts.store.DB().Query(`SELECT account_id, leg, amount, category_id FROM transactions WHERE transfer_id = $1
		ORDER BY CASE leg WHEN 'out' THEN 0 WHEN 'in' THEN 1 ELSE 2 END`, transferID)
	if err != nil {
		ts.t.Fatal(err)
	}
	defer rows.Close()
	var out []legRow
	for rows.Next() {
		var l legRow
		if err := rows.Scan(&l.account, &l.leg, &l.amount, &l.category); err != nil {
			ts.t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

func TestTransferFeeRules(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	pension := alice.account("Fondo pensione", "investment", "pension", 0)
	invFees := alice.systemCategory("investment_fees").ID
	banca := alice.category("Banca", "")

	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	legs := ts.legs(tr.ID)
	if len(legs) != 3 || legs[0].amount != -40000 || legs[1].amount != 40000 || legs[2].amount != -295 ||
		legs[2].account != current.ID || *legs[2].category != invFees || *tr.FeeCostAccountID != broker.ID {
		t.Fatalf("cash to investment: %+v %+v", legs, tr)
	}
	if legs[0].category != nil || legs[1].category != nil {
		t.Fatal("legs have a category")
	}

	tr = alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000, "fee": 150})
	if l := ts.legs(tr.ID); l[2].category != nil || tr.FeeCategoryID != nil || tr.FeeCostAccountID != nil {
		t.Fatalf("cash to cash: %+v", l)
	}
	tr = alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000, "fee": 150, "fee_category_id": banca.ID})
	if l := ts.legs(tr.ID); *l[2].category != banca.ID {
		t.Fatalf("cash to cash, chosen category: %+v", l)
	}
	for _, key := range []string{"investments", "investment_fees"} {
		alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27",
			"amount": 5000, "fee": 150, "fee_category_id": alice.systemCategory(key).ID}, http.StatusUnprocessableEntity, "category_not_assignable")
	}
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27",
		"amount": 5000, "fee": 150, "fee_cost_account_id": cash.ID}, http.StatusUnprocessableEntity, "fee_cost_not_changeable")

	tr = alice.transfer(map[string]any{"from_account_id": broker.ID, "to_account_id": pension.ID, "date": "2026-11-27", "amount": 5000, "fee": 100})
	if *tr.FeeCostAccountID != pension.ID {
		t.Fatal("inv to inv: not the receiving one")
	}
	tr = alice.transfer(map[string]any{"from_account_id": broker.ID, "to_account_id": pension.ID, "date": "2026-11-27", "amount": 5000, "fee": 100, "fee_cost_account_id": broker.ID})
	if *tr.FeeCostAccountID != broker.ID {
		t.Fatal("inv to inv: override ignored")
	}

	tr = alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": pension.ID, "date": "2026-11-27", "amount": 10000, "fee": 200, "fee_account_id": pension.ID})
	if l := ts.legs(tr.ID); l[2].account != pension.ID {
		t.Fatalf("fee paid by the pension: %+v", l)
	}

	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": current.ID, "date": "2026-11-27", "amount": 1},
		http.StatusUnprocessableEntity, "transfer_same_account")
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 1,
		"fee": 1, "fee_account_id": broker.ID}, http.StatusUnprocessableEntity, "fee_payer_invalid")
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 0},
		http.StatusUnprocessableEntity, codeValidationFailed)
	tr = alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000})
	if l := ts.legs(tr.ID); len(l) != 2 {
		t.Fatalf("no fee: %+v", l)
	}
}

func TestLegsAreReadOnly(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	for _, id := range tr.LegIDs {
		alice.wantProblem(http.MethodPatch, "/transactions/"+id, map[string]any{"amount": -1}, http.StatusConflict, "transfer_leg_read_only")
		alice.wantProblem(http.MethodDelete, "/transactions/"+id, nil, http.StatusConflict, "transfer_leg_read_only")
	}
	var leg store.Transaction
	alice.must(http.MethodGet, "/transactions/"+tr.LegIDs[0], nil, http.StatusOK, &leg)
	if leg.Transfer == nil || leg.Transfer.ID != tr.ID || leg.Kind != store.KindTransfer {
		t.Fatalf("%+v", leg)
	}
}

func TestTransferEditRecomputesFee(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	banca := alice.category("Banca", "")
	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000, "fee": 100, "fee_category_id": banca.ID})
	var got store.Transfer
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"amount": 6000}, http.StatusOK, &got)
	if *got.FeeCategoryID != banca.ID {
		t.Fatal("chosen fee category lost on edit")
	}
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"to_account_id": broker.ID}, http.StatusOK, &got)
	if *got.FeeCategoryID != alice.systemCategory("investment_fees").ID || *got.FeeCostAccountID != broker.ID {
		t.Fatalf("not recomputed: %+v", got)
	}
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"fee": 0}, http.StatusOK, &got)
	if l := ts.legs(tr.ID); len(l) != 2 || l[1].account != broker.ID || l[1].amount != 6000 {
		t.Fatalf("legs %+v", l)
	}
	if got.FeeAccountID != nil || got.FeeCategoryID != nil || len(got.LegIDs) != 2 {
		t.Fatalf("stale fee: %+v", got)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, alice.user.ID); n != 2 {
		t.Fatalf("%d transactions", n)
	}
}

func TestDeleteTransferRemovesAllLegs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	alice.must(http.MethodDelete, "/transfers/"+tr.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions`); n != 0 {
		t.Fatalf("%d legs left", n)
	}
}

// Without an account filter a transfer is its outgoing leg, and its fee
// leg stands as an item of its own, in its category.
func TestTransferAppearsOnceInList(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	alice.transaction(map[string]any{"account_id": current.ID, "date": "2026-11-27", "amount": -100})
	p := alice.list("")
	if len(p.Items) != 3 || p.Totals.Count != 3 || p.Totals.Expenses != 100 {
		t.Fatalf("collapsed: %d items, %+v", len(p.Items), p.Totals)
	}
	var transfer, fee *store.Transaction
	for i := range p.Items {
		switch {
		case p.Items[i].Leg != nil && *p.Items[i].Leg == "out":
			transfer = &p.Items[i]
		case p.Items[i].Leg != nil && *p.Items[i].Leg == "fee":
			fee = &p.Items[i]
		}
	}
	if transfer == nil || transfer.Transfer == nil || transfer.Transfer.ID != tr.ID || transfer.Transfer.Fee != 295 {
		t.Fatalf("%+v", transfer)
	}
	if fee == nil || fee.Amount != -295 || *fee.AccountID != current.ID || fee.Transfer == nil || fee.Transfer.ID != tr.ID ||
		fee.CategoryID == nil || *fee.CategoryID != alice.systemCategory("investment_fees").ID {
		t.Fatalf("fee %+v", fee)
	}
	if p := alice.list("category=" + alice.systemCategory("investments").ID); len(p.Items) != 1 || *p.Items[0].Leg != "fee" {
		t.Fatalf("by category: %+v", p.Items)
	}
	if p := alice.list("account=" + current.ID); len(p.Items) != 3 {
		t.Fatalf("legs on the account: %d", len(p.Items))
	}
	if p := alice.list("account=" + broker.ID); len(p.Items) != 1 || p.Items[0].Amount != 40000 {
		t.Fatalf("leg on the investment: %+v", p.Items)
	}
	var page store.TransferPage
	alice.must(http.MethodGet, "/transfers?account="+broker.ID, nil, http.StatusOK, &page)
	if len(page.Items) != 1 || len(page.Items[0].LegIDs) != 3 {
		t.Fatalf("%+v", page)
	}
}

// Issue #26: changing a transfer's accounts keeps the fee's payer on the
// same side instead of carrying the old account over.
func TestTransferEditKeepsFeePayerSide(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	a := alice.account("Conto corrente", "cash", "current", 0)
	b := alice.account("Contanti", "cash", "cash", 0)
	c := alice.account("Carta di credito", "cash", "credit_card", 0)
	tr := alice.transfer(map[string]any{"from_account_id": a.ID, "to_account_id": b.ID, "date": "2026-11-27", "amount": 10000, "fee": 100})
	var got store.Transfer
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"from_account_id": c.ID}, http.StatusOK, &got)
	if *got.FeeAccountID != c.ID {
		t.Fatalf("payer %v, want the new from account", *got.FeeAccountID)
	}
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"from_account_id": b.ID, "to_account_id": c.ID}, http.StatusOK, &got)
	if l := ts.legs(tr.ID); *got.FeeAccountID != b.ID || l[2].account != b.ID {
		t.Fatalf("swapped: payer %v, legs %+v", *got.FeeAccountID, l)
	}
}

// Issue #26: the same for a transfer series.
func TestSeriesEditKeepsFeePayerSide(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	a := alice.account("Conto corrente", "cash", "current", 0)
	b := alice.account("Contanti", "cash", "cash", 0)
	c := alice.account("Carta di credito", "cash", "credit_card", 0)
	s := alice.series(map[string]any{"kind": "transfer", "account_id": a.ID, "to_account_id": b.ID, "amount": 10000, "fee": 100, "fee_account_id": a.ID, "start_date": "2026-12-15"})
	var got store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"account_id": c.ID}, http.StatusOK, &got)
	if got.FeeAccountID == nil || *got.FeeAccountID != c.ID {
		t.Fatalf("payer %v", *got.FeeAccountID)
	}
}

// Issue #74: day 0 of civil.Date is a real date.
func TestPatchTransferDatedEpoch(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "1970-01-01", "amount": 1000})
	var got store.Transfer
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"note": "Giroconto"}, http.StatusOK, &got)
	if got.Date.String() != "1970-01-01" || got.Note != "Giroconto" {
		t.Fatalf("%+v", got)
	}
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "amount": 1000},
		http.StatusUnprocessableEntity, codeValidationFailed)
}

func TestListTransfersFiltersAndPages(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	var ids []string // newest first
	for _, d := range []string{"2026-11-05", "2026-11-10", "2026-11-15", "2026-11-20", "2026-11-25"} {
		tr := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": d, "amount": 5000})
		ids = append([]string{tr.ID}, ids...)
	}
	toBroker := alice.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000})
	bobAcc := bob.account("Conto corrente", "cash", "current", 0)
	bob.transfer(map[string]any{"from_account_id": bobAcc.ID, "to_account_id": bob.account("Contanti", "cash", "cash", 0).ID, "date": "2026-11-26", "amount": 100})

	list := func(query string) store.TransferPage {
		t.Helper()
		var p store.TransferPage
		alice.must(http.MethodGet, "/transfers?"+query, nil, http.StatusOK, &p)
		return p
	}
	if p := list(""); len(p.Items) != 6 || p.Items[0].ID != toBroker.ID || p.NextCursor != nil {
		t.Fatalf("all: %d items", len(p.Items))
	}
	if p := list("account=" + broker.ID); len(p.Items) != 1 || p.Items[0].ID != toBroker.ID {
		t.Fatalf("to account: %+v", p.Items)
	}
	if p := list("account=" + cash.ID); len(p.Items) != 5 {
		t.Fatalf("account: %d items", len(p.Items))
	}
	if p := list("from=2026-11-10&to=2026-11-20"); len(p.Items) != 3 || p.Items[0].ID != ids[1] || p.Items[2].ID != ids[3] {
		t.Fatalf("dates: %+v", p.Items)
	}
	// Pages of two, through the cursor, over the five to Contanti.
	var seen []string
	cursor := ""
	for pages := 0; ; pages++ {
		q := "limit=2&account=" + cash.ID
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		p := list(q)
		for _, it := range p.Items {
			seen = append(seen, it.ID)
			if len(it.LegIDs) != 2 {
				t.Fatalf("legs %v", it.LegIDs)
			}
		}
		if p.NextCursor == nil {
			if pages != 2 {
				t.Fatalf("%d pages", pages+1)
			}
			break
		}
		cursor = *p.NextCursor
	}
	if len(seen) != 5 || seen[0] != ids[0] || seen[4] != ids[4] {
		t.Fatalf("paged %v, want %v", seen, ids)
	}
	alice.wantProblem(http.MethodGet, "/transfers?cursor=garbage", nil, http.StatusUnprocessableEntity, codeInvalid)
	alice.wantProblem(http.MethodGet, "/transfers?from=2026-13-01&limit=500", nil, http.StatusUnprocessableEntity, codeValidationFailed)
}

func TestTransferExternalIDAndFeeCategory(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	body := map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000, "external_id": "bonifico-1"}
	alice.transfer(body)
	alice.wantProblem(http.MethodPost, "/transfers", body, http.StatusConflict, "duplicate_external_id")
	delete(body, "external_id")
	second := alice.transfer(body)
	alice.wantProblem(http.MethodPatch, "/transfers/"+second.ID, map[string]any{"external_id": "bonifico-1"}, http.StatusConflict, "duplicate_external_id")
	// A transaction may carry the same external id: another table.
	alice.transaction(map[string]any{"account_id": current.ID, "date": "2026-11-27", "amount": -100, "external_id": "bonifico-1"})

	// With an investment the fee is Spese di gestione: no other category.
	banca := alice.category("Banca", "")
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": current.ID, "to_account_id": broker.ID, "date": "2026-11-27",
		"amount": 40000, "fee": 295, "fee_category_id": banca.ID}, http.StatusUnprocessableEntity, "category_not_assignable")
	alice.wantProblem(http.MethodPatch, "/transfers/"+second.ID, map[string]any{"to_account_id": broker.ID, "fee": 295, "fee_category_id": banca.ID},
		http.StatusUnprocessableEntity, "category_not_assignable")
}

// Issue #262: an edit keeps the ids and the creation time of the legs that
// stay; a fee that comes or goes brings or takes only its own leg.
func TestTransferEditKeepsItsLegs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	contanti := alice.account("Contanti", "cash", "cash", 0)
	risparmio := alice.account("Conto risparmio", "cash", "savings", 0)
	tr := alice.transfer(map[string]any{"from_account_id": conto.ID, "to_account_id": contanti.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	legs := func() map[string][2]string {
		rows, err := ts.store.DB().Query(`SELECT leg, id, created_at FROM transactions WHERE transfer_id = $1`, tr.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string][2]string{}
		for rows.Next() {
			var leg, id, created string
			if err := rows.Scan(&leg, &id, &created); err != nil {
				t.Fatal(err)
			}
			out[leg] = [2]string{id, created}
		}
		return out
	}
	before := legs()
	ts.clock.Advance(time.Hour)
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"note": "Prelievo", "to_account_id": risparmio.ID, "amount": 50000, "fee": 0}, http.StatusOK, nil)
	after := legs()
	if len(after) != 2 || after["out"] != before["out"] || after["in"] != before["in"] {
		t.Fatalf("legs %v, were %v", after, before)
	}
	if l := ts.legs(tr.ID); l[0].amount != -50000 || l[1].amount != 50000 || l[1].account != risparmio.ID {
		t.Fatalf("legs %+v", l)
	}
	alice.must(http.MethodPatch, "/transfers/"+tr.ID, map[string]any{"fee": 100}, http.StatusOK, nil)
	if again := legs(); len(again) != 3 || again["out"] != before["out"] || again["fee"][0] == before["fee"][0] {
		t.Fatalf("with a fee again: %v", again)
	}
}
