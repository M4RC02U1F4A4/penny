package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) split(body map[string]any) store.Split {
	c.ts.t.Helper()
	var s store.Split
	c.must(http.MethodPost, "/splits", body, http.StatusCreated, &s)
	return s
}

// splitWorld is alice with a card and three categories.
func splitWorld(t *testing.T) (*testServer, *client, store.Account, map[string]string) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	cibo := alice.category("Cibo", "")
	cats := map[string]string{"spesa": alice.category("Spesa", cibo.ID).ID, "casa": alice.category("Casa", "").ID, "svago": alice.category("Svago", "").ID}
	return ts, alice, card, cats
}

// Issue #140: one payment, split into expenses of their own category; the
// account moves once by the total, and each part counts in its category.
func TestSplitCreateAndCount(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	s := alice.split(map[string]any{"account_id": card.ID, "date": "2026-11-28", "merchant": "Supermercato", "note": "spesa grande",
		"parts": []map[string]any{{"category_id": cats["spesa"], "amount": -6240}, {"category_id": cats["casa"], "amount": -1800}, {"category_id": cats["svago"], "amount": -600}}})
	if s.Amount != -8640 || len(s.Parts) != 3 || len(s.PartIDs) != 3 || s.MerchantName == nil || *s.MerchantName != "Supermercato" {
		t.Fatalf("split %+v", s)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE split_id = $1`, s.ID); n != 3 {
		t.Fatalf("%d parts stored", n)
	}
	var acc store.Account
	alice.must(http.MethodGet, "/accounts/"+card.ID, nil, http.StatusOK, &acc)
	if acc.Balance != -8640 {
		t.Fatalf("balance %d", acc.Balance)
	}
	p := alice.list("account=" + card.ID)
	if len(p.Items) != 3 || p.Items[0].SplitID == nil || p.Items[0].Split == nil || p.Items[0].Split.Amount != -8640 || p.Totals.Expenses != 8640 {
		t.Fatalf("list %+v %+v", p.Items, p.Totals)
	}
	if p := alice.list("category=" + cats["casa"]); len(p.Items) != 1 || p.Items[0].Amount != -1800 {
		t.Fatalf("by category %+v", p.Items)
	}
}

func TestSplitValidation(t *testing.T) {
	_, alice, card, cats := splitWorld(t)
	inv := alice.systemCategory("investments")
	base := func(parts []map[string]any) map[string]any {
		return map[string]any{"account_id": card.ID, "date": "2026-11-28", "parts": parts}
	}
	alice.wantProblem(http.MethodPost, "/splits", base([]map[string]any{{"category_id": cats["casa"], "amount": -100}}), http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/splits", base([]map[string]any{{"category_id": cats["casa"], "amount": -100}, {"category_id": cats["svago"], "amount": 50}}),
		http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodPost, "/splits", base([]map[string]any{{"category_id": cats["casa"], "amount": -100}, {"category_id": inv.ID, "amount": -50}}),
		http.StatusUnprocessableEntity, "category_not_assignable")
	invAcc := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	body := base([]map[string]any{{"category_id": cats["casa"], "amount": -100}, {"category_id": cats["svago"], "amount": -50}})
	body["account_id"] = invAcc.ID
	alice.wantProblem(http.MethodPost, "/splits", body, http.StatusUnprocessableEntity, "split_not_cash")
}

// A part changes only through its split; the split changes as a whole.
func TestSplitPartsReadOnlyAndUpdate(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	s := alice.split(map[string]any{"account_id": card.ID, "date": "2026-11-28", "description": "Spesa",
		"parts": []map[string]any{{"category_id": cats["spesa"], "amount": -6240}, {"category_id": cats["casa"], "amount": -1800}}})
	alice.wantProblem(http.MethodPatch, "/transactions/"+s.PartIDs[0], map[string]any{"amount": -1}, http.StatusConflict, "split_part_read_only")
	alice.wantProblem(http.MethodDelete, "/transactions/"+s.PartIDs[0], nil, http.StatusConflict, "split_part_read_only")
	e := alice.event(map[string]any{"name": "Trasloco", "amount": 100000})
	alice.wantProblem(http.MethodPost, "/events/"+e.ID+"/transactions", map[string]any{"ids": []string{s.PartIDs[0]}}, http.StatusConflict, "split_part_read_only")
	var got store.Split
	alice.must(http.MethodPatch, "/splits/"+s.ID, map[string]any{"event_id": e.ID, "parts": []map[string]any{{"category_id": cats["spesa"], "amount": -5000},
		{"category_id": cats["casa"], "amount": -1800}, {"category_id": cats["svago"], "amount": -1240}}}, http.StatusOK, &got)
	if got.Amount != -8040 || len(got.Parts) != 3 || got.Description != "Spesa" {
		t.Fatalf("patched %+v", got)
	}
	if ev := alice.getEvent(e.ID); ev.Spent != 8040 || ev.TransactionCount != 3 {
		t.Fatalf("event %+v", ev)
	}
	alice.must(http.MethodDelete, "/splits/"+s.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = (SELECT user_id FROM accounts WHERE id = $1)`, card.ID); n != 0 {
		t.Fatalf("%d transactions left", n)
	}
}

func TestSplitsRoundTrip(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	alice.split(map[string]any{"account_id": card.ID, "date": "2026-11-28", "merchant": "Supermercato",
		"parts": []map[string]any{{"category_id": cats["spesa"], "amount": -6240}, {"category_id": cats["casa"], "amount": -1800}}})
	first := exportOf(t, alice)
	if len(first.Splits) != 1 || len(first.Transactions) != 0 {
		t.Fatalf("exported %+v %+v", first.Splits, first.Transactions)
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

// Turning a movement into a split happens in one step on the server: the
// split takes its external id and its recurring occurrence (final review,
// findings 1 and 2).
func TestSplitReplacesTransaction(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	old := alice.transaction(map[string]any{"account_id": card.ID, "date": "2026-11-28", "amount": -8040, "external_id": "bank-1", "category_id": cats["spesa"]})
	parts := []map[string]any{{"category_id": cats["spesa"], "amount": -6240}, {"category_id": cats["casa"], "amount": -1800}}
	sp := alice.split(map[string]any{"replaces": old.ID, "account_id": card.ID, "date": "2026-11-28", "parts": parts})
	if sp.ExternalID == nil || *sp.ExternalID != "bank-1" {
		t.Fatalf("split %+v", sp)
	}
	alice.wantProblem(http.MethodGet, "/transactions/"+old.ID, nil, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": card.ID, "date": "2026-11-28", "amount": -8040, "external_id": "bank-1"},
		http.StatusConflict, "duplicate_external_id")
	// A recurring payment keeps its occurrence, now on the first part.
	s := alice.series(map[string]any{"kind": "transaction", "account_id": card.ID, "amount": -5800, "description": "Abbonamento", "start_date": "2026-11-30"})
	posted := alice.list("account=" + card.ID + "&q=Abbonamento").Items[0]
	sp2 := alice.split(map[string]any{"replaces": posted.ID, "account_id": card.ID, "date": "2026-11-30", "parts": []map[string]any{{"category_id": cats["svago"], "amount": -5000}, {"category_id": cats["casa"], "amount": -800}}})
	if n := ts.count(`SELECT COUNT(*) FROM occurrences WHERE series_id = $1 AND transaction_id = $2`, s.ID, sp2.PartIDs[0]); n != 1 {
		t.Fatalf("occurrence not moved")
	}
}

func TestSplitReplacesOnlyAPlainExpense(t *testing.T) {
	_, alice, card, cats := splitWorld(t)
	cash := alice.account("Conto corrente", "cash", "current", 0)
	inv := alice.account("Fondo pensione", "investment", "pension", 0)
	parts := []map[string]any{{"category_id": cats["spesa"], "amount": -50}, {"category_id": cats["casa"], "amount": -50}}
	withCashback := alice.transaction(map[string]any{"account_id": card.ID, "date": "2026-11-28", "amount": -100, "cashback_bp": 100, "cashback_account_id": cash.ID})
	cost := alice.transaction(map[string]any{"account_id": cash.ID, "date": "2026-11-28", "amount": -100, "fee_cost_account_id": inv.ID})
	part := alice.split(map[string]any{"account_id": card.ID, "date": "2026-11-28", "parts": parts}).PartIDs[0]
	for _, id := range []string{withCashback.ID, cost.ID, part} {
		alice.wantProblem(http.MethodPost, "/splits", map[string]any{"replaces": id, "account_id": card.ID, "date": "2026-11-28", "parts": parts},
			http.StatusUnprocessableEntity, "split_replaces_invalid")
	}
}

// Editing a split keeps the ids of the parts that stay (issue #148): parts
// are matched by position, only added or removed ones are inserted or
// deleted, and a replaced recurring payment stays on the first part.
func TestSplitEditKeepsPartIDs(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": card.ID, "amount": -5800, "description": "Abbonamento", "start_date": "2026-11-30"})
	posted := alice.list("account=" + card.ID + "&q=Abbonamento").Items[0]
	sp := alice.split(map[string]any{"replaces": posted.ID, "account_id": card.ID, "date": "2026-11-30",
		"parts": []map[string]any{{"category_id": cats["svago"], "amount": -5000}, {"category_id": cats["casa"], "amount": -800}}})
	var got store.Split
	alice.must(http.MethodPatch, "/splits/"+sp.ID, map[string]any{"note": "condiviso"}, http.StatusOK, &got)
	if len(got.PartIDs) != 2 || got.PartIDs[0] != sp.PartIDs[0] || got.PartIDs[1] != sp.PartIDs[1] {
		t.Fatalf("note edit changed ids: %v → %v", sp.PartIDs, got.PartIDs)
	}
	three := []map[string]any{{"category_id": cats["svago"], "amount": -4000}, {"category_id": cats["casa"], "amount": -800}, {"category_id": cats["spesa"], "amount": -1000}}
	alice.must(http.MethodPatch, "/splits/"+sp.ID, map[string]any{"parts": three}, http.StatusOK, &got)
	if len(got.PartIDs) != 3 || got.PartIDs[0] != sp.PartIDs[0] || got.PartIDs[1] != sp.PartIDs[1] || got.Amount != -5800 {
		t.Fatalf("added part: %v → %+v", sp.PartIDs, got)
	}
	var part store.Transaction
	alice.must(http.MethodGet, "/transactions/"+sp.PartIDs[0], nil, http.StatusOK, &part)
	if part.Amount != -4000 || part.Note != "condiviso" {
		t.Fatalf("first part %+v", part)
	}
	alice.must(http.MethodPatch, "/splits/"+sp.ID, map[string]any{"parts": three[:2]}, http.StatusOK, &got)
	if len(got.PartIDs) != 2 || got.PartIDs[0] != sp.PartIDs[0] || got.PartIDs[1] != sp.PartIDs[1] {
		t.Fatalf("removed part: %v → %v", sp.PartIDs, got.PartIDs)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE split_id = $1`, sp.ID); n != 2 {
		t.Fatalf("%d parts stored", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM occurrences WHERE series_id = $1 AND transaction_id = $2`, s.ID, sp.PartIDs[0]); n != 1 {
		t.Fatalf("occurrence lost")
	}
}

// A split that replaced a recurring payment can be deleted; its occurrence
// stays posted with no movement, as when a movement is deleted (issue #153).
func TestSplitDeleteDetachesItsOccurrence(t *testing.T) {
	ts, alice, card, cats := splitWorld(t)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": card.ID, "amount": -5800, "description": "Abbonamento", "start_date": "2026-11-30"})
	posted := alice.list("account=" + card.ID + "&q=Abbonamento").Items[0]
	sp := alice.split(map[string]any{"replaces": posted.ID, "account_id": card.ID, "date": "2026-11-30",
		"parts": []map[string]any{{"category_id": cats["svago"], "amount": -5000}, {"category_id": cats["casa"], "amount": -800}}})
	alice.must(http.MethodDelete, "/splits/"+sp.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM occurrences WHERE series_id = $1 AND state = 'posted' AND transaction_id IS NULL`, s.ID); n != 1 {
		t.Fatalf("occurrence not kept posted and detached")
	}
}

// Issue #260: a recurring payment split into parts is still recurring
// after an export and an import.
func TestSplitOfASeriesRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -3000, "start_date": "2026-11-30"})
	alice.must(http.MethodPost, "/splits", map[string]any{"account_id": acc.ID, "date": "2026-11-30", "replaces": alice.list("").Items[0].ID,
		"parts": []map[string]any{{"amount": -1000}, {"amount": -2000}}}, http.StatusCreated, nil)
	want := len(alice.list("origin=recurring").Items)
	occ := alice.occurrences(s.ID, "from=2026-11-30&to=2026-11-30")
	if want == 0 || occ[0].TransactionID == nil {
		t.Fatalf("not recurring before: %d, %+v", want, occ)
	}
	doc := exportOf(t, alice)
	bob := ts.register("bob")
	bob.must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	if got := len(bob.list("origin=recurring").Items); got != want {
		t.Fatalf("%d recurring, want %d", got, want)
	}
	again := exportOf(t, bob)
	if x, y := mustJSON(t, doc.Splits), mustJSON(t, again.Splits); x != y {
		t.Fatalf("splits differ:\n%s\n%s", x, y)
	}
	if x, y := mustJSON(t, doc.Occurrences), mustJSON(t, again.Occurrences); x != y {
		t.Fatalf("occurrences differ:\n%s\n%s", x, y)
	}
	// A document from before splits had a key still comes in.
	for i := range doc.Splits {
		doc.Splits[i].Key = ""
	}
	doc.Occurrences[0].SplitKey = nil
	ts.register("carla").must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	// An unknown key is refused.
	wrong := "split-9"
	doc.Occurrences[0].SplitKey = &wrong
	ts.register("dora").must(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, nil)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
