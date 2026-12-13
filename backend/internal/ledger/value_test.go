package ledger

import (
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

var d = civil.MustParse

func TestCashBalance(t *testing.T) {
	acc := Account{Kind: Cash, OpeningDate: d("2026-01-01"), OpeningBalance: 100000}
	flows := []Flow{{d("2026-11-10"), 500}, {d("2026-11-02"), -2000}}
	if v, last := Value(acc, nil, flows, d("2026-11-05")); v != 98000 || last != nil {
		t.Fatalf("got %d %v", v, last)
	}
	if v, _ := Value(acc, nil, flows, d("2026-11-30")); v != 98500 {
		t.Fatalf("end of month %d", v)
	}
	if v, _ := Value(acc, nil, flows, d("2025-12-31")); v != 0 {
		t.Fatalf("before opening %d", v)
	}
}

func TestInvestmentValueDepositShowsAtOnce(t *testing.T) {
	acc := Account{Kind: Investment, OpeningDate: d("2024-09-10")}
	vals := []Valuation{{d("2026-10-31"), 1000000}}
	flows := []Flow{{d("2026-11-15"), 50000}}
	v, last := Value(acc, vals, flows, d("2026-11-15"))
	if v != 1050000 || last == nil || *last != d("2026-10-31") {
		t.Fatalf("got %d %v", v, last)
	}
}

func TestValuationResets(t *testing.T) {
	acc := Account{Kind: Investment, OpeningDate: d("2024-09-10")}
	vals := []Valuation{{d("2026-11-30"), 1040000}, {d("2026-10-31"), 1000000}}
	flows := []Flow{{d("2026-11-15"), 50000}}
	if v, last := Value(acc, vals, flows, d("2026-11-30")); v != 1040000 || *last != d("2026-11-30") {
		t.Fatalf("got %d %v", v, last)
	}
}

func TestFlowOnValuationDayIsIncluded(t *testing.T) {
	acc := Account{Kind: Investment, OpeningDate: d("2024-09-10")}
	vals := []Valuation{{d("2026-11-15"), 1050000}}
	flows := []Flow{{d("2026-11-15"), 50000}}
	if v, _ := Value(acc, vals, flows, d("2026-11-20")); v != 1050000 {
		t.Fatalf("got %d", v)
	}
}

func TestBeforeFirstValuation(t *testing.T) {
	acc := Account{Kind: Investment, OpeningDate: d("2026-01-01"), OpeningBalance: 200000}
	vals := []Valuation{{d("2026-06-30"), 260000}}
	flows := []Flow{{d("2026-03-01"), 50000}, {d("2026-07-01"), 10000}}
	if v, last := Value(acc, vals, flows, d("2026-05-01")); v != 250000 || last != nil {
		t.Fatalf("before the valuation: %d %v", v, last)
	}
	if v, _ := Value(acc, vals, flows, d("2026-07-01")); v != 270000 {
		t.Fatalf("after: %d", v)
	}
}

func TestValidAmount(t *testing.T) {
	if !ValidAmount(MaxAmount) || !ValidAmount(-MaxAmount) || ValidAmount(MaxAmount+1) || ValidAmount(-MaxAmount-1) {
		t.Fatal("limits")
	}
}

// Issue #212: the opening balance enters on the opening date, also when the
// value rests on a valuation dated before it.
func TestValuationBeforeOpening(t *testing.T) {
	acc := Account{Kind: Investment, OpeningDate: d("2026-12-01"), OpeningBalance: 5000000}
	vals := []Valuation{{d("2025-12-31"), 4500000}}
	flows := []Flow{{d("2026-12-05"), 100000}}
	cases := []struct {
		on   string
		want int64
	}{
		{"2025-12-30", 0},
		{"2025-12-31", 4500000},
		{"2026-11-30", 4500000},
		{"2026-12-01", 9500000},
		{"2026-12-13", 9600000},
	}
	for _, c := range cases {
		v, last := Value(acc, vals, flows, d(c.on))
		if v != c.want {
			t.Errorf("%s: %d, want %d", c.on, v, c.want)
		}
		if c.on >= "2025-12-31" && (last == nil || *last != d("2025-12-31")) {
			t.Errorf("%s: last %v", c.on, last)
		}
	}
	// A valuation on the opening date already holds the opening balance.
	vals = []Valuation{{d("2026-12-01"), 5000000}}
	if v, _ := Value(acc, vals, nil, d("2026-12-13")); v != 5000000 {
		t.Fatalf("valuation on the opening date: %d", v)
	}
}
