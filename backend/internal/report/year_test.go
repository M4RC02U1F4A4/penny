package report

import (
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

func TestYearPeriods(t *testing.T) {
	cases := []struct {
		year                        int
		today, from, to, pFrom, pTo string
		partial                     bool
	}{
		{2026, "2026-11-30", "2026-01-01", "2026-11-30", "2025-01-01", "2025-11-30", true},
		{2025, "2026-11-30", "2025-01-01", "2025-12-31", "2024-01-01", "2024-12-31", false},
		{2028, "2028-02-29", "2028-01-01", "2028-02-29", "2027-01-01", "2027-02-28", true},
		{2026, "2026-12-31", "2026-01-01", "2026-12-31", "2025-01-01", "2025-12-31", false},
	}
	for _, c := range cases {
		cur, prev, partial := YearPeriods(c.year, d(c.today))
		if cur != (Period{d(c.from), d(c.to)}) || prev != (Period{d(c.pFrom), d(c.pTo)}) || partial != c.partial {
			t.Errorf("%d on %s: %v %v %v", c.year, c.today, cur, prev, partial)
		}
	}
}

func TestYearEmpty(t *testing.T) {
	b := &book{}
	y := Year(b.Data, nil, nil, 2026, d("2026-11-30"))
	if y.Categories == nil || y.Recurring.Series == nil || y.Recurring.New == nil || y.Movements.TopMerchants == nil ||
		y.Budgets.Items == nil || y.Months == nil {
		t.Fatalf("nil slices: %+v", y)
	}
	if y.Investments != nil || y.Summary.PutAsideBP != nil || y.Movements.Count != 0 || y.NetWorth != (YearNetWorth{}) {
		t.Fatalf("%+v", y)
	}
	if len(y.Months) != 11 {
		t.Fatalf("months %d", len(y.Months))
	}
}

// series marks the last transaction (or the legs of the last transfer)
// as posted by a series.
func (b *book) series(id string, legs int) {
	for i := len(b.Transactions) - legs; i < len(b.Transactions); i++ {
		b.Transactions[i].Recurring, b.Transactions[i].SeriesID = true, s(id)
	}
}

func TestYearFigures(t *testing.T) {
	b := newBook()
	b.Categories = append(b.Categories, Category{ID: "cashback", SystemKey: ledger.KeyCashback})
	// 2025: the gym series starts, Spesa and Ristoranti.
	b.shop("corrente", "2025-03-01", -3000, "abbonamenti", "palestra", "Palestra")
	b.series("palestra", 1)
	b.shop("corrente", "2025-05-10", -10000, "spesa", "supermercato", "Spesa")
	// 2026 up to today, 30 November.
	b.shop("corrente", "2026-01-27", 286000, "stipendio", "", "Stipendio")
	b.series("stipendio", 1)
	b.shop("corrente", "2026-02-01", -3000, "abbonamenti", "palestra", "Palestra")
	b.series("palestra", 1)
	b.shop("corrente", "2026-03-01", -3000, "abbonamenti", "palestra", "Palestra")
	b.series("palestra", 1)
	b.shop("carta", "2026-04-02", -1299, "abbonamenti", "streaming", "Streaming")
	b.series("streaming", 1)
	b.shop("corrente", "2026-04-03", -6000, "spesa", "supermercato", "Spesa")
	b.shop("corrente", "2026-04-10", -4000, "spesa", "supermercato", "Spesa")
	b.shop("carta", "2026-05-05", -3500, "ristoranti", "pizzeria", "Cena")
	b.shop("corrente", "2026-06-01", -2500, "", "", "Edicola")
	b.transfer("corrente", "carta", "2026-06-15", 50000, 100, "corrente", "", "banca")
	b.series("saldo", 3)
	b.shop("carta", "2026-07-01", 450, "cashback", "", "Cashback")
	y := Year(b.Data, nil, nil, 2026, d("2026-11-30"))

	if !y.Partial || y.Year != 2026 || y.Previous.To != d("2025-11-30") {
		t.Fatalf("period %+v", y)
	}
	// Categories: top-level, positive spent, largest first, with last year.
	want := []YearCategory{
		{CategoryID: s("cibo"), Spent: 13500, Previous: 10000},
		{CategoryID: s("abbonamenti"), Spent: 7299, Previous: 3000},
		{CategoryID: nil, Spent: 2500, Previous: 0},
		{CategoryID: s("banca"), Spent: 100, Previous: 0},
	}
	if len(y.Categories) != len(want) {
		t.Fatalf("categories %+v", y.Categories)
	}
	for i, w := range want {
		g := y.Categories[i]
		if key(g.CategoryID) != key(w.CategoryID) || g.Spent != w.Spent || g.Previous != w.Previous {
			t.Errorf("category %d: %+v, want %+v", i, g, w)
		}
	}
	// Recurring: what the series cost; the salary brings money and the
	// transfer series costs only its fee.
	if y.Recurring.Total != 7399 || len(y.Recurring.Series) != 3 ||
		y.Recurring.Series[0].SeriesID != "palestra" || y.Recurring.Series[0].Total != 6000 ||
		y.Recurring.Series[2].SeriesID != "saldo" || y.Recurring.Series[2].Total != 100 {
		t.Fatalf("recurring %+v", y.Recurring)
	}
	// The gym started in 2025; streaming and the card payment are new,
	// in the order they started.
	if len(y.Recurring.New) != 2 || y.Recurring.New[0] != "streaming" || y.Recurring.New[1] != "saldo" {
		t.Fatalf("new %v", y.Recurring.New)
	}
	// 9 transactions and one transfer, its legs not counted again.
	if y.Movements.Count != 10 || y.Movements.Merchants != 4 {
		t.Fatalf("movements %+v", y.Movements)
	}
	top := y.Movements.TopMerchants
	// Most expenses first, then the largest total.
	if len(top) != 3 || *top[0].MerchantID != "supermercato" || top[0].Count != 2 || top[0].Total != 10000 ||
		*top[1].MerchantID != "palestra" || *top[2].MerchantID != "pizzeria" {
		t.Fatalf("top %+v", top)
	}
	if y.Cashback != 450 {
		t.Fatalf("cashback %d", y.Cashback)
	}
	if y.Investments != nil {
		t.Fatalf("no investment moved: %+v", y.Investments)
	}
}

func TestYearBudgets(t *testing.T) {
	b := newBook()
	// 20 € a month on Ristoranti from February: over in April and July.
	for _, m := range []string{"02", "03", "04", "05", "06", "07", "08", "09", "10", "11"} {
		b.tx("carta", "2026-"+m+"-10", -1500, "ristoranti")
	}
	b.tx("carta", "2026-04-20", -1000, "ristoranti")
	b.tx("carta", "2026-07-20", -1000, "ristoranti")
	ended := d("2025-03-31")
	defs := []BudgetDef{
		{ID: "ristoranti", CategoryID: "cibo", Period: BudgetMonth, Start: d("2026-02-01"), Amounts: []BudgetAmount{{From: d("2026-02-01"), Amount: 2000}}},
		// A quarterly one, never over: listed once per quarter.
		{ID: "abbonamenti", CategoryID: "abbonamenti", Period: BudgetQuarter, Start: d("2025-01-01"), Amounts: []BudgetAmount{{From: d("2025-01-01"), Amount: 9000}}},
		// Ended before the year: not listed.
		{ID: "vecchio", CategoryID: "spesa", Period: BudgetCustom, Start: d("2025-03-01"), End: &ended, Amounts: []BudgetAmount{{From: d("2025-03-01"), Amount: 100}}},
	}
	y := Year(b.Data, defs, nil, 2026, d("2026-11-30"))
	if len(y.Budgets.Items) != 2 {
		t.Fatalf("%+v", y.Budgets.Items)
	}
	r, q := y.Budgets.Items[0], y.Budgets.Items[1]
	if r.BudgetID != "ristoranti" || r.Periods != 10 || r.Over != 2 || q.BudgetID != "abbonamenti" || q.Periods != 4 || q.Over != 0 {
		t.Fatalf("%+v %+v", r, q)
	}
}

func TestYearInvestments(t *testing.T) {
	b := newBook()
	b.transfer("corrente", "titoli", "2026-03-01", 100000, 0, "", "", "")
	b.valuation("titoli", "2026-11-30", 105000)
	y := Year(b.Data, nil, nil, 2026, d("2026-11-30"))
	inv := y.Investments
	if inv == nil || inv.PaidIn != 100000 || inv.Gain != 5000 || len(inv.Accounts) != 1 || inv.Accounts[0].AccountID != "titoli" || inv.Accounts[0].Gain != 5000 {
		t.Fatalf("%+v", inv)
	}
	if y.NetWorth.End-y.NetWorth.Start != 5000 {
		t.Fatalf("net worth %+v", y.NetWorth)
	}
}
