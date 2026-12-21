package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) owed() store.OwedList {
	c.ts.t.Helper()
	var l store.OwedList
	c.must(http.MethodGet, "/owed", nil, http.StatusOK, &l)
	return l
}

func (c *client) receive(body map[string]any) []store.Transaction {
	c.ts.t.Helper()
	var out struct{ Items []store.Transaction }
	c.must(http.MethodPost, "/owed/receive", body, http.StatusOK, &out)
	return out.Items
}

// owedWorld is alice with a current account, Ristoranti and Auto, and a
// dinner of 120,00 at Pizzeria Il Forno where Carla and Luca owe 40,00 each.
func owedWorld(t *testing.T) (*testServer, *client, store.Account, map[string]string, store.Transaction) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	cats := map[string]string{"ristoranti": alice.category("Ristoranti", "").ID, "auto": alice.category("Auto", "").ID}
	cena := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-20", "amount": -12000, "merchant": "Pizzeria Il Forno",
		"category_id": cats["ristoranti"], "owed": []map[string]any{{"person": "Carla", "amount": 4000}, {"person": " Luca ", "amount": 4000}}})
	return ts, alice, conto, cats, cena
}

func openOf(sh []store.OwedShare) (n int, sum int64) {
	for _, s := range sh {
		if s.Status == store.OwedOpen {
			n++
			sum += s.Amount
		}
	}
	return n, sum
}

// Issue #200: the expense counts in full and keeps who owes what.
func TestOwedKeptOnTheExpense(t *testing.T) {
	_, alice, _, _, cena := owedWorld(t)
	if len(cena.Owed) != 2 || cena.Owed[0].Person != "Carla" || cena.Owed[1].Person != "Luca" || cena.Owed[1].Amount != 4000 || cena.Owed[0].Status != store.OwedOpen {
		t.Fatalf("owed %+v", cena.Owed)
	}
	if s := alice.summary(); s.Expenses != 12000 {
		t.Fatalf("summary %+v", s)
	}
	p := alice.list("")
	if n, sum := openOf(p.Items[0].Owed); n != 2 || sum != 8000 {
		t.Fatalf("list %+v", p.Items[0].Owed)
	}
	l := alice.owed()
	if len(l.Items) != 2 || l.Items[0].Expense.ID != cena.ID || l.Items[0].Expense.MerchantName == nil || *l.Items[0].Expense.MerchantName != "Pizzeria Il Forno" ||
		l.Items[0].Expense.Amount != -12000 || len(l.People) != 2 {
		t.Fatalf("owed list %+v", l)
	}
}

// "Ricevuto": each share becomes a refund in its expense's category, and
// the expense goes down by it.
func TestOwedReceived(t *testing.T) {
	_, alice, conto, cats, cena := owedWorld(t)
	gita := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-22", "amount": -5000, "description": "Carburante gita",
		"category_id": cats["auto"], "owed": []map[string]any{{"person": "Luca", "amount": 2500}}})
	luca := []string{cena.Owed[1].ID, gita.Owed[0].ID}
	refunds := alice.receive(map[string]any{"ids": luca, "account_id": conto.ID, "date": "2026-11-28"})
	if len(refunds) != 2 || refunds[0].Amount != 4000 || *refunds[0].CategoryID != cats["ristoranti"] || refunds[1].Amount != 2500 ||
		*refunds[1].CategoryID != cats["auto"] || refunds[0].Description != "Luca" || refunds[0].NeedsReview || refunds[0].Date.String() != "2026-11-28" {
		t.Fatalf("refunds %+v", refunds)
	}
	if s := alice.summary(); s.Expenses != 12000+5000-6500 || s.Income != 0 {
		t.Fatalf("summary %+v", s)
	}
	got := alice.tx(cena.ID)
	if got.Owed[1].Status != store.OwedReceived || got.Owed[1].RefundID == nil || *got.Owed[1].RefundID != refunds[0].ID {
		t.Fatalf("share %+v", got.Owed[1])
	}
	if l := alice.owed(); len(l.Items) != 1 || l.Items[0].Person != "Carla" {
		t.Fatalf("still owed %+v", l.Items)
	}
	// A share already received is not received twice.
	alice.wantProblem(http.MethodPost, "/owed/receive", map[string]any{"ids": luca[:1], "account_id": conto.ID, "date": "2026-11-28"},
		http.StatusConflict, "owed_closed")
	// Deleting the refund opens the share again.
	alice.must(http.MethodDelete, "/transactions/"+refunds[0].ID, nil, http.StatusNoContent, nil)
	if got := alice.tx(cena.ID); got.Owed[1].Status != store.OwedOpen || got.Owed[1].RefundID != nil {
		t.Fatalf("reopened %+v", got.Owed[1])
	}
}

// "Ricevuto solo in parte": the share splits in what came back and what
// is still owed; deleting the refund puts them together again.
func TestOwedReceivedInPart(t *testing.T) {
	_, alice, conto, _, cena := owedWorld(t)
	carla := cena.Owed[0].ID
	alice.wantProblem(http.MethodPost, "/owed/receive", map[string]any{"ids": []string{carla}, "account_id": conto.ID, "date": "2026-11-28", "amount": 4001},
		http.StatusUnprocessableEntity, "owed_amount_too_large")
	alice.wantProblem(http.MethodPost, "/owed/receive", map[string]any{"ids": []string{carla, cena.Owed[1].ID}, "account_id": conto.ID, "date": "2026-11-28", "amount": 100},
		http.StatusUnprocessableEntity, codeValidationFailed)
	r := alice.receive(map[string]any{"ids": []string{carla}, "account_id": conto.ID, "date": "2026-11-28", "amount": 2500})
	if len(r) != 1 || r[0].Amount != 2500 {
		t.Fatalf("refund %+v", r)
	}
	got := alice.tx(cena.ID)
	if len(got.Owed) != 3 || got.Owed[0].Amount != 2500 || got.Owed[0].Status != store.OwedReceived ||
		got.Owed[1].Person != "Carla" || got.Owed[1].Amount != 1500 || got.Owed[1].Status != store.OwedOpen {
		t.Fatalf("split share %+v", got.Owed)
	}
	alice.must(http.MethodDelete, "/transactions/"+r[0].ID, nil, http.StatusNoContent, nil)
	if got := alice.tx(cena.ID); len(got.Owed) != 2 || got.Owed[0].Person != "Carla" || got.Owed[0].Amount != 4000 || got.Owed[0].Status != store.OwedOpen {
		t.Fatalf("merged back %+v", got.Owed)
	}
}

// An income typed by hand ("Bonifico da Carla") is linked to the share it
// pays back: it moves into the expense's category.
func TestOwedLinkedToAnIncome(t *testing.T) {
	_, alice, conto, cats, cena := owedWorld(t)
	in := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-25", "amount": 4000, "description": "Bonifico da Carla"})
	big := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-25", "amount": 4500})
	exp := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-25", "amount": -4000})
	carla := "/owed/" + cena.Owed[0].ID + "/link"
	alice.wantProblem(http.MethodPost, carla, map[string]any{"transaction_id": big.ID}, http.StatusUnprocessableEntity, "owed_amount_too_large")
	alice.wantProblem(http.MethodPost, carla, map[string]any{"transaction_id": exp.ID}, http.StatusUnprocessableEntity, "owed_not_income")
	var got store.Transaction
	alice.must(http.MethodPost, carla, map[string]any{"transaction_id": in.ID}, http.StatusOK, &got)
	if *got.CategoryID != cats["ristoranti"] || got.NeedsReview || got.Description != "Bonifico da Carla" {
		t.Fatalf("linked %+v", got)
	}
	if c := alice.tx(cena.ID); c.Owed[0].Status != store.OwedReceived || *c.Owed[0].RefundID != in.ID {
		t.Fatalf("share %+v", c.Owed[0])
	}
	// One income pays back one share.
	alice.wantProblem(http.MethodPost, "/owed/"+cena.Owed[1].ID+"/link", map[string]any{"transaction_id": in.ID}, http.StatusConflict, "owed_already_linked")
	// The amount and category of a refund follow its share.
	alice.wantProblem(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"amount": 3000}, http.StatusConflict, "owed_refund_read_only")
	alice.wantProblem(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"category_id": cats["auto"]}, http.StatusConflict, "owed_refund_read_only")
	alice.must(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"note": "ok", "date": "2026-11-26"}, http.StatusOK, nil)
	// A new category on the expense moves its refunds too.
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"category_id": cats["auto"]}, http.StatusOK, nil)
	if r := alice.tx(in.ID); *r.CategoryID != cats["auto"] {
		t.Fatalf("refund category %+v", r)
	}
}

// "Lascia perdere": the share is closed and stays at the user's charge.
func TestOwedForgiven(t *testing.T) {
	_, alice, _, _, cena := owedWorld(t)
	var sh store.OwedShare
	alice.must(http.MethodPost, "/owed/"+cena.Owed[0].ID+"/forgive", nil, http.StatusOK, &sh)
	if sh.Status != store.OwedForgiven || sh.ForgivenOn == nil || sh.ForgivenOn.String() != "2026-11-30" {
		t.Fatalf("forgiven %+v", sh)
	}
	if l := alice.owed(); len(l.Items) != 1 {
		t.Fatalf("owed %+v", l.Items)
	}
	if s := alice.summary(); s.Expenses != 12000 {
		t.Fatalf("summary %+v", s)
	}
	alice.wantProblem(http.MethodPost, "/owed/"+cena.Owed[0].ID+"/forgive", nil, http.StatusConflict, "owed_closed")
}

// The shares are edited with their expense: the open ones are replaced,
// the closed ones stay, and together they fit in the expense.
func TestOwedEditedWithTheExpense(t *testing.T) {
	ts, alice, conto, _, cena := owedWorld(t)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-11-20", "amount": -1000,
		"owed": []map[string]any{{"person": "Carla", "amount": 1001}}}, http.StatusUnprocessableEntity, "owed_over_amount")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-11-20", "amount": 1000,
		"owed": []map[string]any{{"person": "Carla", "amount": 100}}}, http.StatusUnprocessableEntity, "owed_not_expense")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-11-20", "amount": -1000,
		"owed": []map[string]any{{"person": " ", "amount": 100}}}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": "2026-11-20", "amount": -1000,
		"owed": []map[string]any{{"person": "Carla", "amount": 0}}}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"date": "2026-11-20", "amount": -1000, "draft": true,
		"owed": []map[string]any{{"person": "Carla", "amount": 100}}}, http.StatusUnprocessableEntity, "owed_not_expense")

	alice.receive(map[string]any{"ids": []string{cena.Owed[0].ID}, "account_id": conto.ID, "date": "2026-11-28"})
	var got store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"owed": []map[string]any{{"person": "Luca", "amount": 3000}, {"person": "Bea", "amount": 2000}}},
		http.StatusOK, &got)
	if len(got.Owed) != 3 || got.Owed[0].Person != "Carla" || got.Owed[0].Status != store.OwedReceived || got.Owed[2].Person != "Bea" {
		t.Fatalf("edited %+v", got.Owed)
	}
	// 40 received + 50 open: the expense cannot go below 90.
	alice.wantProblem(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"amount": -8999}, http.StatusUnprocessableEntity, "owed_over_amount")
	alice.wantProblem(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"amount": 12000}, http.StatusUnprocessableEntity, "owed_not_expense")
	alice.wantProblem(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"draft": true}, http.StatusUnprocessableEntity, "owed_not_expense")
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"owed": []map[string]any{}}, http.StatusOK, &got)
	if len(got.Owed) != 1 {
		t.Fatalf("emptied %+v", got.Owed)
	}
	// Deleting the expense takes its shares; the refund stays an income.
	alice.must(http.MethodDelete, "/transactions/"+cena.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM owed_shares`); n != 0 {
		t.Fatalf("%d shares left", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE amount = 4000`); n != 1 {
		t.Fatalf("refund gone")
	}
}

// One user never reaches another's shares.
func TestOwedOtherUser(t *testing.T) {
	ts, _, _, _, cena := owedWorld(t)
	bob := ts.register("bob")
	conto := bob.account("Conto corrente", "cash", "current", 0)
	bob.wantProblem(http.MethodPost, "/owed/receive", map[string]any{"ids": []string{cena.Owed[0].ID}, "account_id": conto.ID, "date": "2026-11-28"},
		http.StatusNotFound, codeNotFound)
	bob.wantProblem(http.MethodPost, "/owed/"+cena.Owed[0].ID+"/forgive", nil, http.StatusNotFound, codeNotFound)
	if l := bob.owed(); len(l.Items) != 0 || len(l.People) != 0 {
		t.Fatalf("bob sees %+v", l)
	}
}

// The shares travel in the export, open, received and let go, and come
// back the same.
func TestOwedExportedAndImported(t *testing.T) {
	ts, alice, conto, _, cena := owedWorld(t)
	alice.receive(map[string]any{"ids": []string{cena.Owed[0].ID}, "account_id": conto.ID, "date": "2026-11-28", "amount": 1000})
	alice.must(http.MethodPost, "/owed/"+cena.Owed[1].ID+"/forgive", nil, http.StatusOK, nil)
	doc := exportOf(t, alice)
	if len(doc.Owed) != 3 || doc.Owed[0].RefundKey == nil || doc.Owed[2].ForgivenOn == nil {
		t.Fatalf("exported %+v", doc.Owed)
	}
	bob := ts.register("bob")
	bob.must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	got := exportOf(t, bob)
	x, _ := json.Marshal(doc)
	y, _ := json.Marshal(got)
	if string(x) != string(y) {
		t.Fatalf("round trip:\n%s\n%s", x, y)
	}
	if l := bob.owed(); len(l.Items) != 1 || l.Items[0].Amount != 3000 {
		t.Fatalf("bob owed %+v", l.Items)
	}

	// An import refers to an expense and a refund it has.
	bad := got
	bad.Owed = append(bad.Owed[:0:0], got.Owed...)
	k := "nope"
	bad.Owed[0].RefundKey = &k
	carla := ts.register("carla")
	carla.wantProblem(http.MethodPost, "/import", bad, http.StatusUnprocessableEntity, codeValidationFailed)
}

// Issue #250: what comes back lowers the event of the expense too, and
// follows the expense when it changes event.
func TestOwedRefundGoesInTheEvent(t *testing.T) {
	_, alice, conto, _, cena := owedWorld(t)
	vacanza := alice.event(map[string]any{"name": "Vacanza", "amount": 50000})
	compleanno := alice.event(map[string]any{"name": "Compleanno", "amount": 20000})
	add := func(event string, ids ...string) {
		alice.must(http.MethodPost, "/events/"+event+"/transactions", map[string]any{"ids": ids}, http.StatusNoContent, nil)
	}
	add(vacanza.ID, cena.ID)
	alice.receive(map[string]any{"ids": []string{cena.Owed[0].ID}, "account_id": conto.ID, "date": "2026-11-25"})
	mano := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-26", "amount": 4000, "description": "Luca"})
	alice.must(http.MethodPost, "/owed/"+cena.Owed[1].ID+"/link", map[string]any{"transaction_id": mano.ID}, http.StatusOK, nil)
	if e := alice.getEvent(vacanza.ID); e.Spent != 4000 {
		t.Fatalf("spent %d", e.Spent)
	}
	add(compleanno.ID, cena.ID)
	if a, b := alice.getEvent(vacanza.ID).Spent, alice.getEvent(compleanno.ID).Spent; a != 0 || b != 4000 {
		t.Fatalf("after moving: %d and %d", a, b)
	}
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"event_id": vacanza.ID}, http.StatusOK, nil)
	if a, b := alice.getEvent(vacanza.ID).Spent, alice.getEvent(compleanno.ID).Spent; a != 4000 || b != 0 {
		t.Fatalf("after the edit: %d and %d", a, b)
	}
	// A refund put in an event of its own by hand stays there.
	add(compleanno.ID, mano.ID)
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"event_id": nil}, http.StatusOK, nil)
	if a, b := alice.getEvent(vacanza.ID).Spent, alice.getEvent(compleanno.ID).Spent; a != 0 || b != -4000 {
		t.Fatalf("after leaving: %d and %d", a, b)
	}
}

// An income already in an event keeps it when it is linked.
func TestOwedLinkKeepsTheIncomesEvent(t *testing.T) {
	_, alice, conto, _, cena := owedWorld(t)
	vacanza := alice.event(map[string]any{"name": "Vacanza", "amount": 50000})
	altro := alice.event(map[string]any{"name": "Compleanno", "amount": 20000})
	alice.must(http.MethodPost, "/events/"+vacanza.ID+"/transactions", map[string]any{"ids": []string{cena.ID}}, http.StatusNoContent, nil)
	mano := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-26", "amount": 4000, "event_id": altro.ID})
	var got store.Transaction
	alice.must(http.MethodPost, "/owed/"+cena.Owed[1].ID+"/link", map[string]any{"transaction_id": mano.ID}, http.StatusOK, &got)
	if got.EventID == nil || *got.EventID != altro.ID {
		t.Fatalf("event %v", got.EventID)
	}
}
