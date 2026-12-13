package api

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) transaction(body map[string]any) store.Transaction {
	c.ts.t.Helper()
	var t store.Transaction
	c.must(http.MethodPost, "/transactions", body, http.StatusCreated, &t)
	return t
}

func (c *client) list(query string) store.TransactionPage {
	c.ts.t.Helper()
	var p store.TransactionPage
	c.must(http.MethodGet, "/transactions?"+query, nil, http.StatusOK, &p)
	return p
}

func TestCreateWithoutCategoryNeedsReview(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Carta di credito", "cash", "credit_card", 0)
	tr := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -2140, "description": "Pagamento POS 4471"})
	if !tr.NeedsReview || tr.Kind != store.KindExpense {
		t.Fatalf("%+v", tr)
	}
	tr = alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -100, "needs_review": false})
	if tr.NeedsReview {
		t.Fatal("explicit false ignored")
	}
	spesa := alice.category("Spesa", "")
	tr = alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "category_id": spesa.ID})
	if tr.NeedsReview {
		t.Fatal("categorised marked for review")
	}
	if p := alice.list("needs_review=true"); p.Totals.Count != 1 {
		t.Fatalf("to review %d", p.Totals.Count)
	}
}

func TestMerchantByNameCreatedOnce(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	a := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-22", "amount": -5000, "merchant": "Supermercato"})
	b := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "merchant": " supermercato "})
	if a.MerchantID == nil || b.MerchantID == nil || *a.MerchantID != *b.MerchantID || *b.MerchantName != "Supermercato" {
		t.Fatalf("%v %v", a.MerchantID, b.MerchantID)
	}
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -1, "merchant": "x", "merchant_id": *a.MerchantID},
		http.StatusUnprocessableEntity, codeValidationFailed)
}

func TestDuplicateExternalID(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	body := map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "external_id": "riga-1"}
	alice.transaction(body)
	alice.wantProblem(http.MethodPost, "/transactions", body, http.StatusConflict, "duplicate_external_id")
}

func TestBatchAllOrNothing(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	items := []map[string]any{
		{"account_id": acc.ID, "date": "2026-11-01", "amount": -100},
		{"account_id": acc.ID, "date": "2026-11-31", "amount": -200},
		{"account_id": acc.ID, "date": "2026-11-03", "amount": -300},
	}
	r := alice.do(http.MethodPost, "/transactions/batch", map[string]any{"items": items})
	if r.status != http.StatusBadRequest {
		t.Fatalf("bad date: %d %s", r.status, r.body) // not even JSON of the schema
	}
	items[1]["date"] = "2026-11-02"
	items[1]["amount"] = 0
	p := alice.wantProblem(http.MethodPost, "/transactions/batch", map[string]any{"items": items}, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Line == nil || *p.Errors[0].Line != 1 {
		t.Fatalf("%+v", p.Errors)
	}
	items[1]["amount"] = -200
	items[2]["account_id"] = "missing"
	p = alice.wantProblem(http.MethodPost, "/transactions/batch", map[string]any{"items": items}, http.StatusUnprocessableEntity, codeValidationFailed)
	if *p.Errors[0].Line != 2 || p.Errors[0].Code != codeNotFound {
		t.Fatalf("%+v", p.Errors)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions`); n != 0 {
		t.Fatalf("%d written", n)
	}
}

// A line the store refuses names its line, field and code, and says why.
func TestBatchLineRefusedByStore(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	items := []map[string]any{
		{"account_id": acc.ID, "date": "2026-11-01", "amount": -100},
		{"account_id": acc.ID, "date": "2026-11-02", "amount": -200, "category_id": alice.systemCategory("investment_fees").ID},
	}
	p := alice.wantProblem(http.MethodPost, "/transactions/batch", map[string]any{"items": items}, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 {
		t.Fatalf("%+v", p.Errors)
	}
	e := p.Errors[0]
	if e.Line == nil || *e.Line != 1 || e.Field != "category_id" || e.Code != "category_not_assignable" || e.Detail == "" {
		t.Fatalf("%+v", e)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions`); n != 0 {
		t.Fatalf("%d written", n)
	}
}

func TestBatchReportsDuplicates(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	first := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-01", "amount": -100, "external_id": "a"})
	var out struct{ Items []store.BatchResult }
	alice.must(http.MethodPost, "/transactions/batch", map[string]any{"items": []map[string]any{
		{"account_id": acc.ID, "date": "2026-11-01", "amount": -100, "external_id": "a"},
		{"account_id": acc.ID, "date": "2026-11-02", "amount": -200, "external_id": "b"},
		{"account_id": acc.ID, "date": "2026-11-02", "amount": -200, "external_id": "b"},
	}}, http.StatusOK, &out)
	want := []string{"duplicate", "created", "duplicate"}
	for i, r := range out.Items {
		if r.Status != want[i] {
			t.Fatalf("line %d: %+v", i, r)
		}
	}
	if out.Items[0].ID != first.ID || out.Items[2].ID != out.Items[1].ID {
		t.Fatalf("ids %+v", out.Items)
	}
}

func TestFilters(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	ristoranti := alice.category("Ristoranti", cibo.ID)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "category_id": spesa.ID, "merchant": "Supermercato"})
	alice.transaction(map[string]any{"account_id": card.ID, "date": "2026-11-30", "amount": -3850, "category_id": ristoranti.ID, "note": "cena con amici"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-27", "amount": 286000, "description": "Stipendio novembre"})
	cases := map[string]int{
		"category=" + cibo.ID:           2,
		"category=" + spesa.ID:          1,
		"category=none":                 1,
		"account=" + card.ID:            1,
		"q=SUPERMERC":                   1,
		"q=amici":                       1,
		"q=" + url.QueryEscape("%"):     0,
		"kind=income":                   1,
		"kind=expense":                  2,
		"from=2026-11-28&to=2026-11-29": 1,
	}
	for q, want := range cases {
		if p := alice.list(q); len(p.Items) != want || p.Totals.Count != want {
			t.Errorf("%s: %d items, count %d, want %d", q, len(p.Items), p.Totals.Count, want)
		}
	}
	all := alice.list("")
	if all.Totals.Income != 286000 || all.Totals.Expenses != 10262 {
		t.Fatalf("totals %+v", all.Totals)
	}
	alice.wantProblem(http.MethodGet, "/transactions?kind=other&limit=0", nil, http.StatusUnprocessableEntity, codeValidationFailed)
}

// Issue #230: the search ignores accents and case, every letter's, as the
// interface's own filters do.
func TestSearchIgnoresAccents(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-12-01", "amount": -350, "merchant": "Caffè Roma"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-12-02", "amount": -1200, "description": "ÉTÉ IN MONTAGNA", "note": "Più tardi"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-12-03", "amount": -900, "description": "Sconto 50%_estate"})
	cases := map[string]int{
		"caffe":       1,
		"CAFFÈ":       1,
		"caffè roma":  1,
		"piu":         1,
		"PIÙ TARDI":   1,
		"ete":         1,
		"été in mont": 1,
		"50%_":        1,
		"50%x":        0,
		"5_%":         0,
		"caffè latte": 0,
	}
	for q, want := range cases {
		if p := alice.list("q=" + url.QueryEscape(q)); len(p.Items) != want || p.Totals.Count != want {
			t.Errorf("q=%q: %d items, count %d, want %d", q, len(p.Items), p.Totals.Count, want)
		}
	}
}

// Issue #45: the list counts income and expenses as the reports do.
func TestListCountsLikeReports(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 100000)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Conto titoli", "investment", "brokerage", 0)
	alice.transfer(map[string]any{"from_account_id": acc.ID, "to_account_id": cash.ID, "date": "2026-11-10", "amount": 5000, "fee": 150})
	alice.transfer(map[string]any{"from_account_id": acc.ID, "to_account_id": broker.ID, "date": "2026-11-11", "amount": 40000, "fee": 295})
	alice.transaction(map[string]any{"account_id": broker.ID, "date": "2026-11-12", "amount": 4500, "description": "Dividendo"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-13", "amount": -2000, "description": "Spesa"})

	all := alice.list("")
	var sum struct {
		Summary struct{ Income, Expenses int64 }
	}
	alice.must(http.MethodGet, "/reports/summary?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &sum)
	if all.Totals.Income != sum.Summary.Income || all.Totals.Expenses != sum.Summary.Expenses || all.Totals.Expenses != 2150 {
		t.Fatalf("list %+v, report %+v", all.Totals, sum.Summary)
	}
	fee := func(p store.TransactionPage) bool {
		for _, it := range p.Items {
			if it.Leg != nil && *it.Leg == "fee" && it.Amount == -150 {
				return true
			}
		}
		return false
	}
	if p := alice.list("kind=expense"); len(p.Items) != 2 || !fee(p) || p.Totals.Expenses != 2150 {
		t.Fatalf("kind=expense %+v", p)
	}
	if p := alice.list("category=none"); !fee(p) {
		t.Fatalf("category=none %+v", p.Items)
	}
	if p := alice.list("kind=income"); len(p.Items) != 0 || p.Totals.Income != 0 {
		t.Fatalf("kind=income %+v", p)
	}
	if p := alice.list("kind=transfer"); len(p.Items) != 4 {
		t.Fatalf("kind=transfer: %d items", len(p.Items))
	}
}

func TestPaginationStable(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	items := make([]map[string]any, 120)
	for i := range items {
		items[i] = map[string]any{"account_id": acc.ID, "date": fmt.Sprintf("2026-11-%02d", 1+i%5), "amount": -(i + 1)}
	}
	alice.must(http.MethodPost, "/transactions/batch", map[string]any{"items": items}, http.StatusOK, nil)
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	var last string
	for {
		q := "limit=50"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		p := alice.list(q)
		pages++
		for _, it := range p.Items {
			key := it.Date.String() + it.ID
			if seen[it.ID] || (last != "" && key > last) {
				t.Fatalf("out of order or repeated: %s", it.ID)
			}
			seen[it.ID] = true
			last = key
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if len(seen) != 120 || pages != 3 {
		t.Fatalf("%d items in %d pages", len(seen), pages)
	}
	alice.wantProblem(http.MethodGet, "/transactions?cursor=garbage", nil, http.StatusUnprocessableEntity, codeInvalid)
}

func TestCannotUseInvestmentFees(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	fees := alice.systemCategory("investment_fees")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -100, "category_id": fees.ID},
		http.StatusUnprocessableEntity, "category_not_assignable")
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -100,
		"category_id": alice.systemCategory("investments").ID}, http.StatusUnprocessableEntity, "category_not_assignable")
}

func TestPatchTransaction(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Carta di credito", "cash", "credit_card", 0)
	tr := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -2140, "merchant": "Supermercato"})
	spesa := alice.category("Spesa", "")
	var got store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"category_id": spesa.ID, "needs_review": false, "merchant_id": nil}, http.StatusOK, &got)
	if got.NeedsReview || got.CategoryID == nil || got.MerchantID != nil || got.Amount != -2140 {
		t.Fatalf("%+v", got)
	}
	alice.must(http.MethodDelete, "/transactions/"+tr.ID, nil, http.StatusNoContent, nil)
}

func TestBodyReferencesOtherUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	bobAcc := bob.account("Conto corrente", "cash", "current", 0)
	bobCat := bob.category("Spesa", "")
	bobMer := bob.merchant("Supermercato")
	for name, body := range map[string]map[string]any{
		"account":  {"account_id": bobAcc.ID, "date": "2026-11-29", "amount": -1},
		"category": {"account_id": acc.ID, "date": "2026-11-29", "amount": -1, "category_id": bobCat.ID},
		"merchant": {"account_id": acc.ID, "date": "2026-11-29", "amount": -1, "merchant_id": bobMer.ID},
	} {
		if r := alice.do(http.MethodPost, "/transactions", body); r.status != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	own := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -1})
	alice.wantProblem(http.MethodPatch, "/transactions/"+own.ID, map[string]any{"category_id": bobCat.ID}, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": acc.ID, "to_account_id": bobAcc.ID, "date": "2026-11-29", "amount": 100},
		http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/transfers", map[string]any{"from_account_id": acc.ID, "to_account_id": alice.account("Contanti", "cash", "cash", 0).ID,
		"date": "2026-11-29", "amount": 100, "fee": 1, "fee_account_id": bobAcc.ID}, http.StatusNotFound, codeNotFound)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE user_id = $1`, alice.user.ID); n != 1 {
		t.Fatalf("%d written", n)
	}
}

func TestAmountLimits(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": 1000000000001},
		http.StatusUnprocessableEntity, codeValidationFailed)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": 1000000000000})
}

// PATCH changes any field of a transaction and checks it as POST does.
func TestPatchTransactionFields(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	tr := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -2140, "description": "Pagamento POS"})
	var got store.Transaction
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"account_id": card.ID, "date": "2026-11-28", "amount": 500,
		"description": "  Rimborso  ", "merchant": "Supermercato", "external_id": "riga-7"}, http.StatusOK, &got)
	if *got.AccountID != card.ID || got.Date.String() != "2026-11-28" || got.Amount != 500 || got.Description != "Rimborso" ||
		got.Kind != store.KindIncome || got.MerchantName == nil || *got.MerchantName != "Supermercato" || got.ExternalID == nil || *got.ExternalID != "riga-7" {
		t.Fatalf("%+v", got)
	}
	// The merchant by name is the one that exists, whatever the case.
	if m := alice.merchant("Pizzeria Il Forno"); m.ID == *got.MerchantID {
		t.Fatal("two merchants share an id")
	}
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"merchant": "pizzeria il forno"}, http.StatusOK, &got)
	if *got.MerchantName != "Pizzeria Il Forno" {
		t.Fatalf("merchant %v", *got.MerchantName)
	}

	other := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -100})
	alice.wantProblem(http.MethodPatch, "/transactions/"+other.ID, map[string]any{"external_id": "riga-7"}, http.StatusConflict, "duplicate_external_id")
	alice.wantProblem(http.MethodPatch, "/transactions/"+other.ID, map[string]any{"category_id": alice.systemCategory("investment_fees").ID},
		http.StatusUnprocessableEntity, "category_not_assignable")
	alice.wantProblem(http.MethodPatch, "/transactions/"+other.ID, map[string]any{"account_id": "missing"}, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPatch, "/transactions/"+other.ID, map[string]any{"amount": 0}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.must(http.MethodPatch, "/transactions/"+tr.ID, map[string]any{"external_id": nil}, http.StatusOK, &got)
	if got.ExternalID != nil {
		t.Fatalf("external id not cleared: %v", *got.ExternalID)
	}
	alice.must(http.MethodPatch, "/transactions/"+other.ID, map[string]any{"external_id": "riga-7"}, http.StatusOK, nil)
}

func TestListByMerchantAndTransfers(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	super := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "merchant": "Supermercato"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-28", "amount": -3850, "merchant": "Pizzeria Il Forno"})
	tr := alice.transfer(map[string]any{"from_account_id": acc.ID, "to_account_id": cash.ID, "date": "2026-11-27", "amount": 5000})
	if p := alice.list("merchant=" + *super.MerchantID); len(p.Items) != 1 || p.Items[0].ID != super.ID {
		t.Fatalf("merchant: %+v", p.Items)
	}
	// Without an account a transfer is its outgoing leg, with the transfer.
	p := alice.list("kind=transfer")
	if len(p.Items) != 1 || p.Items[0].Transfer == nil || p.Items[0].Transfer.ID != tr.ID || *p.Items[0].Leg != "out" {
		t.Fatalf("kind=transfer: %+v", p.Items)
	}
	if p := alice.list("kind=transfer&account=" + cash.ID); len(p.Items) != 1 || *p.Items[0].Leg != "in" {
		t.Fatalf("kind=transfer on the to account: %+v", p.Items)
	}
}

// Issue #181: no merchant, the amount without sign, the origin, and only
// cashbacks or refunds.
func TestMoreFilters(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	spesa := alice.category("Spesa", "")
	stipendio := alice.category("Stipendio", "")
	cashback := alice.systemCategory("cashback")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-04", "amount": -6258, "category_id": spesa.ID, "merchant": "Supermercato"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-05", "amount": -1240, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-06", "amount": 1000, "category_id": spesa.ID, "description": "Reso"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-27", "amount": 286000, "category_id": stipendio.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-28", "amount": 150, "category_id": cashback.ID})
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "description": "Telefono", "start_date": "2026-09-05"})
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-05"}, http.StatusCreated, nil)

	cases := map[string][]int64{
		"merchant=none":                   {-1199, -1240, 1000, 286000, 150},
		"amount_min=1000&amount_max=7000": {-6258, -1240, 1000, -1199},
		"amount_min=100000":               {286000},
		"amount_max=200":                  {150},
		"origin=recurring":                {-1199},
		"origin=manual":                   {-6258, -1240, 1000, 286000, 150},
		"only=cashback":                   {150},
		"only=refunds":                    {1000},
		"only=refunds&amount_min=5000":    {},
		"kind=expense&origin=manual":      {-6258, -1240},
	}
	for q, want := range cases {
		p := alice.list(q)
		got := map[int64]int{}
		for _, tx := range p.Items {
			got[tx.Amount]++
		}
		ok := len(p.Items) == len(want) && p.Totals.Count == len(want)
		for _, a := range want {
			if got[a] != 1 {
				ok = false
			}
		}
		if !ok {
			t.Errorf("%s: got %v (count %d), want %v", q, got, p.Totals.Count, want)
		}
	}
	for _, q := range []string{"origin=other", "only=gifts", "amount_min=abc", "amount_max=-5"} {
		alice.wantProblem(http.MethodGet, "/transactions?"+q, nil, http.StatusUnprocessableEntity, codeValidationFailed)
	}
}
