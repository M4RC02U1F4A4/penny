package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// Issue #166: a draft needs only a date and an amount; without the flag
// the account is still required.
func TestDraftNeedsOnlyDateAndAmount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	d := alice.transaction(map[string]any{"date": "2026-11-30", "amount": -3800, "draft": true})
	if !d.Draft || d.AccountID != nil || d.Kind != store.KindExpense || d.NeedsReview {
		t.Fatalf("%+v", d)
	}
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"date": "2026-11-30", "amount": -3800},
		http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"date": "2026-11-30", "amount": -3800, "draft": false},
		http.StatusUnprocessableEntity, codeValidationFailed)
}

func (c *client) balance(accountID string) int64 {
	c.ts.t.Helper()
	var a store.Account
	c.must(http.MethodGet, "/accounts/"+accountID, nil, http.StatusOK, &a)
	return a.Balance
}

func (c *client) summary() report.Summary {
	c.ts.t.Helper()
	var sum struct{ Summary report.Summary }
	c.must(http.MethodGet, "/reports/summary?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &sum)
	return sum.Summary
}

// A draft is listed but counts in nothing: balances, reports, budgets,
// events, the totals of a list. Completing it makes it count.
func TestDraftCountsInNothingUntilCompleted(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 100000)
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	cibo := alice.category("Cibo", "")
	risto := alice.category("Ristoranti", cibo.ID)
	alice.budget(monthlyBody(cibo.ID, "2026-11-01", 40000))
	e := alice.event(map[string]any{"name": "Weekend in montagna", "amount": 30000})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-10", "amount": -2000, "category_id": risto.ID, "event_id": e.ID})
	stipendio := alice.category("Stipendio", "")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-12", "amount": 50000, "category_id": stipendio.ID})

	// A draft on an account, in a category and an event, and one with
	// nothing but date and amount.
	onAcc := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -1500, "category_id": risto.ID,
		"event_id": e.ID, "merchant": "Pizzeria Il Forno", "draft": true})
	bare := alice.transaction(map[string]any{"date": "2026-11-30", "amount": -3800, "description": "Pizzeria Il Forno", "draft": true})
	alice.transaction(map[string]any{"date": "2026-11-29", "amount": 2500, "draft": true})

	if b := alice.balance(acc.ID); b != 148000 {
		t.Fatalf("balance %d", b)
	}
	if s := alice.summary(); s.Income != 50000 || s.Expenses != 2000 {
		t.Fatalf("summary %+v", s)
	}
	if bs := alice.budgetReport(""); len(bs) != 1 || bs[0].Spent != 2000 {
		t.Fatalf("budget %+v", bs)
	}
	if ev := alice.getEvent(e.ID); ev.Spent != 2000 {
		t.Fatalf("event %+v", ev)
	}
	all := alice.list("")
	if all.Totals.Count != 5 || all.Totals.Income != 50000 || all.Totals.Expenses != 2000 {
		t.Fatalf("list totals %+v", all.Totals)
	}
	if p := alice.list("draft=true"); p.Totals.Count != 3 {
		t.Fatalf("drafts %d", p.Totals.Count)
	}
	if p := alice.list("draft=false"); p.Totals.Count != 2 {
		t.Fatalf("not drafts %d", p.Totals.Count)
	}
	if p := alice.list("account=" + acc.ID); p.Totals.Count != 3 {
		t.Fatalf("account list %d", p.Totals.Count)
	}

	// Completing needs an account, then the usual rules apply.
	alice.wantProblem(http.MethodPatch, "/transactions/"+bare.ID, map[string]any{"draft": false},
		http.StatusUnprocessableEntity, "account_required")
	var done store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+bare.ID, map[string]any{"draft": false, "account_id": card.ID}, http.StatusOK, &done)
	if done.Draft || done.AccountID == nil || *done.AccountID != card.ID || !done.NeedsReview {
		t.Fatalf("completed %+v", done)
	}
	alice.must(http.MethodPatch, "/transactions/"+onAcc.ID, map[string]any{"draft": false}, http.StatusOK, nil)
	if b := alice.balance(card.ID); b != -3800 {
		t.Fatalf("card %d", b)
	}
	if s := alice.summary(); s.Expenses != 7300 {
		t.Fatalf("summary after %+v", s)
	}
	if ev := alice.getEvent(e.ID); ev.Spent != 3500 {
		t.Fatalf("event after %+v", ev)
	}

	// A movement can go back to being a draft, and lose its account then.
	var back store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+done.ID, map[string]any{"draft": true, "account_id": nil}, http.StatusOK, &back)
	if !back.Draft || back.AccountID != nil || alice.balance(card.ID) != 0 {
		t.Fatalf("back to draft %+v", back)
	}
	// Only a draft can be without an account.
	alice.wantProblem(http.MethodPatch, "/transactions/"+onAcc.ID, map[string]any{"account_id": nil},
		http.StatusUnprocessableEntity, "account_required")
}

// A draft is only an income or an expense: no cashback, and what needs an
// account (capital flow, management cost, event) needs it on a draft too.
func TestDraftRefusals(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Carta di credito", "cash", "credit_card", 0)
	broker := alice.account("Conto titoli", "investment", "brokerage", 0)
	e := alice.event(map[string]any{"name": "Natale", "amount": 20000})
	for name, body := range map[string]map[string]any{
		"cashback":     {"account_id": acc.ID, "cashback_bp": 100, "cashback_account_id": acc.ID},
		"capital flow": {"capital_flow": true},
		"fee cost":     {"fee_cost_account_id": broker.ID},
		"event":        {"event_id": e.ID},
	} {
		body["date"], body["amount"], body["draft"] = "2026-11-30", -1000, true
		if r := alice.do(http.MethodPost, "/transactions", body); r.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	// A draft without an account cannot join an event either.
	d := alice.transaction(map[string]any{"date": "2026-11-30", "amount": -1000, "draft": true})
	if r := alice.do(http.MethodPost, "/events/"+e.ID+"/transactions", map[string]any{"ids": []string{d.ID}}); r.status != http.StatusUnprocessableEntity {
		t.Errorf("event of a bare draft: %d %s", r.status, r.body)
	}
	// An expense with a cashback cannot become a draft.
	cb := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-30", "amount": -1000, "cashback_bp": 100, "cashback_account_id": acc.ID})
	alice.wantProblem(http.MethodPatch, "/transactions/"+cb.ID, map[string]any{"draft": true}, http.StatusUnprocessableEntity, "draft_not_allowed")
	// Transfers have no draft.
	if r := alice.do(http.MethodPost, "/transfers", map[string]any{"from_account_id": acc.ID, "to_account_id": broker.ID,
		"date": "2026-11-30", "amount": 1000, "draft": true}); r.status != http.StatusBadRequest && r.status != http.StatusUnprocessableEntity {
		t.Errorf("transfer draft: %d %s", r.status, r.body)
	}
}

// Drafts go through export and import, account or not.
func TestDraftRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.transaction(map[string]any{"date": "2026-11-30", "amount": -3800, "description": "Pizzeria Il Forno", "draft": true})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -1200, "draft": true})
	first := exportOf(t, alice)

	bob := ts.register("bob")
	b, _ := json.Marshal(first)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", exportdoc.Version
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	if p := bob.list("draft=true"); p.Totals.Count != 2 {
		t.Fatalf("drafts after import %d", p.Totals.Count)
	}
	second := exportOf(t, bob)
	x, _ := json.Marshal(first)
	y, _ := json.Marshal(second)
	if string(x) != string(y) {
		t.Fatalf("round trip differs:\n%s\n%s", x, y)
	}
}
