package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) event(body map[string]any) store.Event {
	c.ts.t.Helper()
	var e store.Event
	c.must(http.MethodPost, "/events", body, http.StatusCreated, &e)
	return e
}

func (c *client) getEvent(id string) store.Event {
	c.ts.t.Helper()
	var e store.Event
	c.must(http.MethodGet, "/events/"+id, nil, http.StatusOK, &e)
	return e
}

// Issue #136: an event adds up the transactions put in it, of any
// category, refunds included, and splits them by top category.
func TestEventSpentAndBreakdown(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	viaggi := alice.category("Viaggi", "")
	cibo := alice.category("Cibo", "")
	risto := alice.category("Ristoranti", cibo.ID)
	e := alice.event(map[string]any{"name": "Vacanza in Sardegna", "amount": 150000, "start": "2027-07-03", "end": "2027-07-10"})
	if e.State != "upcoming" || e.Spent != 0 || e.Color == "" || e.Icon == "" {
		t.Fatalf("created %+v", e)
	}
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -42000, "category_id": viaggi.ID, "event_id": e.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-21", "amount": -6000, "category_id": risto.ID, "event_id": e.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-22", "amount": 1000, "category_id": risto.ID, "event_id": e.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-22", "amount": -9900, "category_id": viaggi.ID}) // not in it
	got := alice.getEvent(e.ID)
	if got.Spent != 47000 || got.TransactionCount != 3 || len(got.Categories) != 2 ||
		got.Categories[0].CategoryID == nil || *got.Categories[0].CategoryID != viaggi.ID || got.Categories[0].Spent != 42000 ||
		*got.Categories[1].CategoryID != cibo.ID || got.Categories[1].Spent != 5000 {
		t.Fatalf("event %+v", got)
	}
	if p := alice.list("event=" + e.ID); len(p.Items) != 3 || p.Items[0].EventID == nil || *p.Items[0].EventID != e.ID {
		t.Fatalf("filtered %+v", p.Items)
	}
	var list struct{ Items []store.Event }
	alice.must(http.MethodGet, "/events", nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Spent != 47000 {
		t.Fatalf("list %+v", list.Items)
	}
}

func TestEventStates(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	for _, c := range []struct {
		body  map[string]any
		state string
	}{
		{map[string]any{"name": "Trasloco", "amount": 200000, "start": "2026-11-20"}, "ongoing"},
		{map[string]any{"name": "Senza date", "amount": 1000}, "ongoing"},
		{map[string]any{"name": "Weekend a Torino", "amount": 40000, "start": "2026-11-14", "end": "2026-11-16"}, "ended"},
		{map[string]any{"name": "Vacanza", "amount": 150000, "start": "2027-07-03"}, "upcoming"},
	} {
		if e := alice.event(c.body); e.State != c.state {
			t.Errorf("%v: %s", c.body["name"], e.State)
		}
	}
	alice.wantProblem(http.MethodPost, "/events", map[string]any{"name": "x", "amount": 1, "start": "2026-11-20", "end": "2026-11-19"}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/events", map[string]any{"name": "", "amount": 1}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/events", map[string]any{"name": "x", "amount": -1}, http.StatusUnprocessableEntity, codeValidationFailed)
}

// Only what counts as income or expense can join an event, and a
// cashback never does: it is an extra, not a refund (maintainer's call).
func TestEventRefusesWhatIsNotIncomeOrExpense(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cash := alice.account("Conto corrente", "cash", "current", 0)
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	inv := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	e := alice.event(map[string]any{"name": "Vacanza", "amount": 100000})
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": inv.ID, "date": "2026-11-20", "amount": -100, "event_id": e.ID},
		http.StatusUnprocessableEntity, "event_not_allowed")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": cash.ID, "date": "2026-11-20", "amount": -100, "fee_cost_account_id": inv.ID, "event_id": e.ID},
		http.StatusUnprocessableEntity, "event_not_allowed")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": cash.ID, "date": "2026-11-20", "amount": -100, "event_id": "nope"},
		http.StatusNotFound, codeNotFound)
	// An expense with cashback: the expense is in the event, its cashback is not.
	exp := alice.transaction(map[string]any{"account_id": card.ID, "date": "2026-11-20", "amount": -40000, "event_id": e.ID,
		"cashback_bp": 100, "cashback_account_id": cash.ID})
	if got := alice.getEvent(e.ID); got.Spent != 40000 || got.TransactionCount != 1 {
		t.Fatalf("event %+v", got)
	}
	alice.wantProblem(http.MethodPatch, "/transactions/"+*alice.tx(exp.ID).CashbackTransactionID, map[string]any{"event_id": e.ID},
		http.StatusConflict, "cashback_read_only")
	// Moving the expense to an investment account is refused while it is in the event.
	alice.wantProblem(http.MethodPatch, "/transactions/"+exp.ID, map[string]any{"account_id": inv.ID, "cashback_bp": nil}, http.StatusUnprocessableEntity, "event_not_allowed")
}

func TestEventAddMany(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	inv := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	a := alice.event(map[string]any{"name": "Trasloco", "amount": 200000})
	b := alice.event(map[string]any{"name": "Vacanza", "amount": 100000})
	t1 := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -100, "event_id": b.ID})
	t2 := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-21", "amount": -200})
	t3 := alice.transaction(map[string]any{"account_id": inv.ID, "date": "2026-11-21", "amount": -300})
	alice.wantProblem(http.MethodPost, "/events/"+a.ID+"/transactions", map[string]any{"ids": []string{t1.ID, t3.ID}}, http.StatusUnprocessableEntity, "event_not_allowed")
	if got := alice.tx(t1.ID); got.EventID == nil || *got.EventID != b.ID {
		t.Fatalf("a refused batch changed %+v", got.EventID)
	}
	alice.must(http.MethodPost, "/events/"+a.ID+"/transactions", map[string]any{"ids": []string{t1.ID, t2.ID}}, http.StatusNoContent, nil)
	if ga, gb := alice.getEvent(a.ID), alice.getEvent(b.ID); ga.Spent != 300 || gb.Spent != 0 {
		t.Fatalf("moved: %d %d", ga.Spent, gb.Spent)
	}
	alice.wantProblem(http.MethodPost, "/events/"+a.ID+"/transactions", map[string]any{"ids": []string{}}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/events/"+a.ID+"/transactions", map[string]any{"ids": []string{"nope"}}, http.StatusNotFound, codeNotFound)
	// Out of the event by hand.
	var out store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+t2.ID, map[string]any{"event_id": nil}, http.StatusOK, &out)
	if out.EventID != nil || alice.getEvent(a.ID).Spent != 100 {
		t.Fatalf("removed %+v", out.EventID)
	}
}

func TestEventDeleteKeepsTransactionsAndArchive(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	e := alice.event(map[string]any{"name": "Trasloco", "amount": 200000})
	tx := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -100, "event_id": e.ID})
	var got store.Event
	alice.must(http.MethodPatch, "/events/"+e.ID, map[string]any{"archived": true, "name": "Trasloco in centro"}, http.StatusOK, &got)
	if !got.Archived || got.Name != "Trasloco in centro" {
		t.Fatalf("patched %+v", got)
	}
	var list struct{ Items []store.Event }
	alice.must(http.MethodGet, "/events", nil, http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Fatalf("archived listed %+v", list.Items)
	}
	alice.must(http.MethodGet, "/events?archived=true", nil, http.StatusOK, &list)
	if len(list.Items) != 1 {
		t.Fatalf("archived missing %+v", list.Items)
	}
	alice.must(http.MethodDelete, "/events/"+e.ID, nil, http.StatusNoContent, nil)
	if got := alice.tx(tx.ID); got.EventID != nil {
		t.Fatalf("still in the event %+v", got.EventID)
	}
}

func TestEventsAreOwnedByTheirUser(t *testing.T) {
	ts := newTestServer(t)
	alice, bob := ts.register("alice"), ts.register("bob")
	e := alice.event(map[string]any{"name": "Trasloco", "amount": 200000})
	acc := bob.account("Conto corrente", "cash", "current", 0)
	bob.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -100, "event_id": e.ID},
		http.StatusNotFound, codeNotFound)
	var list struct{ Items []store.Event }
	bob.must(http.MethodGet, "/events", nil, http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Fatalf("bob sees %+v", list.Items)
	}
}

// Events and the transactions in them travel in the export.
func TestEventsRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	e := alice.event(map[string]any{"name": "Vacanza", "amount": 150000, "start": "2027-07-03", "end": "2027-07-10"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -42000, "event_id": e.ID})
	archived := alice.event(map[string]any{"name": "Weekend", "amount": 40000})
	alice.must(http.MethodPatch, "/events/"+archived.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	first := exportOf(t, alice)
	if len(first.Events) != 2 || first.Transactions[0].EventKey == nil {
		t.Fatalf("exported %+v %+v", first.Events, first.Transactions)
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

// A cashback typed by hand, in the Cashback category, stays out of events
// too (final review, finding 4); so does a transfer leg.
func TestEventRefusesHandCashbackAndLegs(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	cb := alice.systemCategory("cashback")
	e := alice.event(map[string]any{"name": "Vacanza", "amount": 100000})
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": 2000, "category_id": cb.ID, "event_id": e.ID},
		http.StatusUnprocessableEntity, "event_not_allowed")
	in := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": 2000, "event_id": e.ID})
	alice.wantProblem(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"category_id": cb.ID}, http.StatusUnprocessableEntity, "event_not_allowed")
	other := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": 2000, "category_id": cb.ID})
	alice.wantProblem(http.MethodPost, "/events/"+e.ID+"/transactions", map[string]any{"ids": []string{other.ID}}, http.StatusUnprocessableEntity, "event_not_allowed")
	tr := alice.transfer(map[string]any{"from_account_id": acc.ID, "to_account_id": card.ID, "date": "2026-11-20", "amount": 5000})
	alice.wantProblem(http.MethodPost, "/events/"+e.ID+"/transactions", map[string]any{"ids": []string{tr.LegIDs[0]}}, http.StatusUnprocessableEntity, "event_not_allowed")
}
