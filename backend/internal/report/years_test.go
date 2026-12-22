package report

import (
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// yearsBook has every kind of money that moves the net worth: income and
// expenses, capital flows, fees on either side, openings inside the window
// and an investment that loses and then gains.
func yearsBook() *book {
	b := newBook()
	b.Accounts[0].OpeningBalance = 500000 // corrente, 2024-01-01
	b.Accounts = append(b.Accounts,
		Account{ID: "deposito", Kind: ledger.Cash, OpeningDate: d("2025-05-01"), OpeningBalance: 100000},
		Account{ID: "fondo", Kind: ledger.Investment, OpeningDate: d("2025-06-01"), OpeningBalance: 200000})
	b.tx("corrente", "2024-02-10", 300000, "stipendio")
	b.tx("corrente", "2024-03-10", -120000, "spesa")
	b.tx("corrente", "2025-02-10", 320000, "stipendio")
	b.tx("corrente", "2025-03-10", -100000, "spesa")
	b.tx("corrente", "2025-03-12", 10000, "spesa") // a refund
	b.tx("corrente", "2025-04-10", -40000, "abbonamenti")
	b.tx("corrente", "2026-02-10", 330000, "stipendio")
	b.tx("corrente", "2026-03-10", -400000, "spesa")
	b.transfer("corrente", "titoli", "2024-05-01", 100000, 300, "corrente", "titoli", "gestione")
	b.transfer("corrente", "titoli", "2025-05-01", 50000, 200, "titoli", "titoli", "gestione")
	b.transfer("corrente", "carta", "2025-07-01", 20000, 100, "corrente", "", "banca")
	b.capital("pensione", "2025-09-01", 80000, "stipendio")
	b.valuation("titoli", "2024-12-31", 90000)
	b.valuation("titoli", "2025-12-31", 150000)
	b.valuation("titoli", "2026-10-31", 170000)
	b.valuation("fondo", "2026-10-31", 210000)
	return b
}

func TestYearsNetWorthAddsUp(t *testing.T) {
	b := yearsBook()
	today := d("2026-11-30")
	for from := 2022; from <= 2026; from++ {
		for to := from; to <= 2026; to++ {
			y := Years(b.Data, from, to, today)
			n := y.NetWorth
			if got := n.Start + y.Summary.PutAside + n.Opening + n.Gain - n.Fees; got != n.End {
				t.Errorf("%d–%d: %d, want %d: %+v put aside %d", from, to, got, n.End, n, y.Summary.PutAside)
			}
			if last := y.Years[len(y.Years)-1]; last.NetWorth != n.End {
				t.Errorf("%d–%d: last year ends at %d, window at %d", from, to, last.NetWorth, n.End)
			}
		}
	}
	y := Years(b.Data, 2025, 2026, today)
	if y.NetWorth.Opening != 300000 || y.NetWorth.Fees != 200 {
		t.Fatalf("%+v", y.NetWorth)
	}
}

func TestYearsAgreeWithYear(t *testing.T) {
	b := yearsBook()
	today := d("2026-11-30")
	y := Years(b.Data, 2024, 2026, today)
	if len(y.Years) != 3 || !y.Partial || y.From != d("2024-01-01") || y.To != today {
		t.Fatalf("%+v", y)
	}
	for i, one := range y.Years {
		want := Year(b.Data, nil, nil, one.Year, today)
		if one.Year != 2024+i || one.Partial != want.Partial || one.To != want.To || one.Summary.PutAside != want.Summary.PutAside ||
			one.Summary.Income != want.Summary.Income || one.NetWorth != want.NetWorth.End ||
			one.Investments == nil || one.Investments.Gain != want.Investments.Gain {
			t.Errorf("%d: %+v, want %+v", one.Year, one, want)
		}
	}
	// Largest total first; the refund is netted, a year without it is 0.
	want := []struct {
		id    string
		spent [3]int64
	}{{"cibo", [3]int64{120000, 90000, 400000}}, {"abbonamenti", [3]int64{0, 40000, 0}}, {"banca", [3]int64{0, 100, 0}}}
	if len(y.Categories) != len(want) {
		t.Fatalf("categories %+v", y.Categories)
	}
	for i, w := range want {
		g := y.Categories[i]
		if key(g.CategoryID) != w.id || [3]int64(g.Spent) != w.spent || g.Total != w.spent[0]+w.spent[1]+w.spent[2] {
			t.Errorf("category %d: %+v, want %+v", i, g, w)
		}
	}
}

// The totals are the sum of the columns, also when a refund comes a year
// after its expense.
func TestYearsSummaryIsTheSumOfTheYears(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2024-03-01", 200000, "stipendio")
	b.tx("corrente", "2024-12-20", -50000, "spesa")
	b.tx("corrente", "2025-01-10", 50000, "spesa")
	y := Years(b.Data, 2024, 2025, d("2026-11-30"))
	if y.Summary.Expenses != 50000 || y.Summary.Income != 250000 || y.Summary.PutAside != 200000 || *y.Summary.PutAsideBP != 8000 {
		t.Fatalf("%+v", y.Summary)
	}
}

func TestYearsCompare(t *testing.T) {
	b := yearsBook()
	today := d("2026-11-30")
	cases := []struct {
		name     string
		from, to int
		opened   string
		today    string
		want     *YearsSpan
	}{
		{"the current year is not whole", 2024, 2026, "2024-01-01", "2026-11-30", &YearsSpan{2024, 2025}},
		{"nor is the one the first account opened in", 2023, 2026, "2023-06-01", "2026-11-30", &YearsSpan{2024, 2025}},
		{"one whole year is not a comparison", 2025, 2026, "2024-01-01", "2026-11-30", nil},
		{"the last day makes it whole", 2025, 2026, "2024-01-01", "2026-12-31", &YearsSpan{2025, 2026}},
	}
	for _, c := range cases {
		b.Accounts[0].OpeningDate = d(c.opened)
		got := Years(b.Data, c.from, c.to, d(c.today)).Compare
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	empty := Years(Data{}, 2022, 2026, today)
	if empty.Compare != nil || empty.Categories == nil || len(empty.Years) != 5 || empty.Years[0].Investments != nil {
		t.Fatalf("%+v", empty)
	}
}
