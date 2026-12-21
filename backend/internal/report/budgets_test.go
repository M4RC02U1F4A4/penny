package report

import (
	"math"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

func monthly(category, start string, carry bool, amounts ...BudgetAmount) BudgetDef {
	if len(amounts) == 0 {
		amounts = []BudgetAmount{{From: d(start), Amount: 40000}}
	}
	return BudgetDef{ID: "b-" + category, CategoryID: category, Period: BudgetMonth, Start: d(start), Carry: carry, Amounts: amounts}
}

// one returns the status of the only budget, failing when there is not
// exactly one.
func one(t *testing.T, got []BudgetStatus) BudgetStatus {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("got %d statuses, want 1: %+v", len(got), got)
	}
	return got[0]
}

func TestBudgetSpentNetOfRefundsWithSubcategories(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-30", -9000, "spesa") // November: another period
	b.tx("corrente", "2026-12-03", -10000, "spesa")
	b.tx("carta", "2026-12-05", -5000, "ristoranti")
	b.tx("carta", "2026-12-06", 1000, "ristoranti") // a refund lowers spent
	b.tx("corrente", "2026-12-07", -2000, "cibo")
	b.tx("corrente", "2026-12-08", -999, "abbonamenti")
	b.tx("titoli", "2026-12-09", -3000, "cibo") // investment account: not an expense
	s := one(t, Budgets(b.Data, []BudgetDef{monthly("cibo", "2026-12-01", false)}, nil, d("2026-12-01"), d("2026-12-18")))
	if s.Spent != 16000 || s.Available != 40000 || s.Left != 24000 || s.From != d("2026-12-01") || s.To != d("2026-12-31") {
		t.Errorf("got %+v", s)
	}
}

func TestBudgetSubcategoryBudgetIsIndependent(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-12-03", -10000, "spesa")
	b.tx("carta", "2026-12-05", -5000, "ristoranti")
	got := Budgets(b.Data, []BudgetDef{monthly("cibo", "2026-12-01", false), monthly("spesa", "2026-12-01", false)}, nil, d("2026-12-01"), d("2026-12-18"))
	if len(got) != 2 || got[0].Spent != 15000 || got[1].Spent != 10000 {
		t.Errorf("got %+v", got)
	}
}

// carryBook spends 340 € in October and 490 € in November on Cibo.
func carryBook() *book {
	b := newBook()
	b.tx("corrente", "2026-10-10", -34000, "spesa")
	b.tx("corrente", "2026-11-10", -49000, "spesa")
	return b
}

func TestBudgetCarriesBothWays(t *testing.T) {
	b := carryBook()
	def := monthly("cibo", "2026-10-01", true)
	nov := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-11-01"), d("2026-12-18")))
	if nov.CarryIn != 6000 || nov.Available != 46000 || nov.Status != BudgetClosed {
		t.Errorf("November: %+v", nov)
	}
	dec := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-12-01"), d("2026-12-18")))
	if dec.CarryIn != -3000 || dec.Available != 37000 {
		t.Errorf("December: %+v", dec)
	}
}

func TestBudgetWithoutCarry(t *testing.T) {
	dec := one(t, Budgets(carryBook().Data, []BudgetDef{monthly("cibo", "2026-10-01", false)}, nil, d("2026-12-01"), d("2026-12-18")))
	if dec.CarryIn != 0 || dec.Available != 40000 {
		t.Errorf("got %+v", dec)
	}
}

func TestBudgetCarryFollowsAnEditedPastTransaction(t *testing.T) {
	b := carryBook()
	b.Transactions[0].Amount = -24000 // October corrected: 160 € left instead of 60
	dec := one(t, Budgets(b.Data, []BudgetDef{monthly("cibo", "2026-10-01", true)}, nil, d("2026-12-01"), d("2026-12-18")))
	if dec.CarryIn != 7000 {
		t.Errorf("got %+v", dec)
	}
}

func TestBudgetAmountHistoryAndReset(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-10-10", -30000, "spesa")
	def := monthly("cibo", "2026-10-01", true,
		BudgetAmount{From: d("2026-10-01"), Amount: 40000},
		BudgetAmount{From: d("2026-11-01"), Amount: 50000},
		BudgetAmount{From: d("2026-12-01"), Amount: 50000, ResetCarry: true})
	nov := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-11-01"), d("2026-12-18")))
	if nov.Amount != 50000 || nov.CarryIn != 10000 || nov.Available != 60000 {
		t.Errorf("November: %+v", nov)
	}
	dec := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-12-01"), d("2026-12-18")))
	if dec.Amount != 50000 || dec.CarryIn != 0 {
		t.Errorf("December: %+v", dec)
	}
}

func TestBudgetQuarterYearAndStart(t *testing.T) {
	b := newBook()
	q := BudgetDef{ID: "q", CategoryID: "cibo", Period: BudgetQuarter, Start: d("2026-10-01"), Amounts: []BudgetAmount{{From: d("2026-10-01"), Amount: 60000}}}
	y := BudgetDef{ID: "y", CategoryID: "abbonamenti", Period: BudgetYear, Start: d("2026-01-01"), Amounts: []BudgetAmount{{From: d("2026-01-01"), Amount: 60000}}}
	got := Budgets(b.Data, []BudgetDef{q, y}, nil, d("2026-11-01"), d("2026-12-18"))
	if len(got) != 2 || got[0].From != d("2026-10-01") || got[0].To != d("2026-12-31") || got[1].From != d("2026-01-01") || got[1].To != d("2026-12-31") {
		t.Errorf("got %+v", got)
	}
	if got := Budgets(b.Data, []BudgetDef{q}, nil, d("2026-09-01"), d("2026-12-18")); len(got) != 0 {
		t.Errorf("before its start: %+v", got)
	}
}

func TestBudgetCustomOverlap(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-20", -10000, "cibo")
	b.tx("corrente", "2026-12-12", -7000, "cibo") // after its end
	end := d("2026-12-10")
	c := BudgetDef{ID: "c", CategoryID: "cibo", Period: BudgetCustom, Start: d("2026-11-15"), End: &end, Amounts: []BudgetAmount{{From: d("2026-11-15"), Amount: 50000}}}
	s := one(t, Budgets(b.Data, []BudgetDef{c}, nil, d("2026-12-01"), d("2026-12-18")))
	if s.From != d("2026-11-15") || s.To != end || s.Spent != 10000 || s.Status != BudgetClosed {
		t.Errorf("got %+v", s)
	}
	if got := Budgets(b.Data, []BudgetDef{c}, nil, d("2026-10-01"), d("2026-12-18")); len(got) != 0 {
		t.Errorf("October: %+v", got)
	}
}

func TestBudgetArchivedStopsBeforeItsPeriod(t *testing.T) {
	b := newBook()
	on := d("2026-12-05")
	def := monthly("cibo", "2026-10-01", true)
	def.ArchivedOn = &on
	if got := Budgets(b.Data, []BudgetDef{def}, nil, d("2026-12-01"), d("2026-12-18")); len(got) != 0 {
		t.Errorf("December: %+v", got)
	}
	if got := Budgets(b.Data, []BudgetDef{def}, nil, d("2026-11-01"), d("2026-12-18")); len(got) != 1 {
		t.Errorf("November: %+v", got)
	}
}

func TestBudgetFuturePeriodIsNotShown(t *testing.T) {
	if got := Budgets(newBook().Data, []BudgetDef{monthly("cibo", "2026-10-01", true)}, nil, d("2027-01-01"), d("2026-12-18")); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestBudgetPace(t *testing.T) {
	for _, c := range []struct {
		spent  int64
		status string
	}{{20000, BudgetOnTrack}, {30000, BudgetAbovePace}, {45000, BudgetOver}} {
		b := newBook()
		b.tx("corrente", "2026-12-03", -c.spent, "spesa")
		s := one(t, Budgets(b.Data, []BudgetDef{monthly("cibo", "2026-12-01", false)}, nil, d("2026-12-01"), d("2026-12-18")))
		if s.Status != c.status || s.ElapsedBP == nil || *s.ElapsedBP != 5806 {
			t.Errorf("spent %d: %+v", c.spent, s)
		}
	}
}

// A subscription paid early in the month is not extrapolated, and one due
// later counts as upcoming.
func TestBudgetPaceDoesNotExtrapolateRecurring(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-12-02", -4598, "abbonamenti")
	b.Transactions[0].Recurring = true
	due := []Due{
		{SeriesID: "musica", CategoryID: "abbonamenti", Description: "Musica", Date: d("2026-12-22"), Amount: -1299},
		{SeriesID: "cinema", CategoryID: "abbonamenti", Description: "Cinema", Date: d("2027-01-05"), Amount: -999}, // next period
		{SeriesID: "spesa", CategoryID: "spesa", Description: "Spesa", Date: d("2026-12-20"), Amount: -5000},        // other category
	}
	def := monthly("abbonamenti", "2026-12-01", false, BudgetAmount{From: d("2026-12-01"), Amount: 6000})
	s := one(t, Budgets(b.Data, []BudgetDef{def}, due, d("2026-12-01"), d("2026-12-18")))
	if s.Spent != 4598 || s.Upcoming != 1299 || len(s.Due) != 1 || s.Projected == nil || *s.Projected != 5897 || s.Status != BudgetOnTrack {
		t.Errorf("got %+v", s)
	}
}

func TestBudgetPeriodOf(t *testing.T) {
	for _, c := range []struct {
		kind, date, from, to string
	}{
		{BudgetMonth, "2026-02-14", "2026-02-01", "2026-02-28"},
		{BudgetQuarter, "2026-05-14", "2026-04-01", "2026-06-30"},
		{BudgetQuarter, "2026-12-31", "2026-10-01", "2026-12-31"},
		{BudgetYear, "2026-07-01", "2026-01-01", "2026-12-31"},
	} {
		if p := periodOf(c.kind, d(c.date)); p != (Period{d(c.from), d(c.to)}) {
			t.Errorf("%s %s: %v", c.kind, c.date, p)
		}
	}
	if !IsPeriodStart(BudgetQuarter, d("2026-10-01")) || IsPeriodStart(BudgetQuarter, d("2026-11-01")) || !IsPeriodStart(BudgetMonth, civil.MustParse("2026-11-01")) {
		t.Error("IsPeriodStart")
	}
}

// A reset zeroes the carry into its own period only: the next period
// carries again (final review, finding 1).
func TestBudgetResetIsForItsPeriodOnly(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-12-10", -30000, "spesa")
	def := monthly("cibo", "2026-11-01", true,
		BudgetAmount{From: d("2026-11-01"), Amount: 40000},
		BudgetAmount{From: d("2026-12-01"), Amount: 40000, ResetCarry: true})
	jan := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2027-01-01"), d("2027-01-18")))
	if jan.CarryIn != 10000 {
		t.Errorf("January carries %d, want 10000", jan.CarryIn)
	}
}

// Issue #138: the suggestion averages the last complete periods before the
// current one, net of refunds and with subcategories, rounded to 10 €.
func TestBudgetSuggestion(t *testing.T) {
	b := newBook()
	for _, m := range []string{"06", "07", "08", "09", "10", "11"} {
		b.tx("corrente", "2026-"+m+"-10", -40000, "spesa")
	}
	b.tx("carta", "2026-11-12", -1230, "ristoranti")
	b.tx("carta", "2026-11-13", 500, "ristoranti")  // a refund lowers it
	b.tx("corrente", "2026-12-05", -99900, "spesa") // the current month is left out
	b.tx("corrente", "2026-05-05", -99900, "spesa") // seven months ago: out
	s := BudgetSuggestion(b.Data, "cibo", BudgetMonth, d("2026-12-18"))
	if s == nil || len(s.Periods) != 6 || s.Periods[0].From != d("2026-06-01") || s.Periods[5].Spent != 40730 ||
		s.Average != 40122 || s.Min != 40000 || s.Max != 40730 || s.Suggested != 40000 {
		t.Fatalf("got %+v", s)
	}
	if s := BudgetSuggestion(b.Data, "abbonamenti", BudgetMonth, d("2026-12-18")); s != nil {
		t.Errorf("nothing spent, got %+v", s)
	}
	q := BudgetSuggestion(b.Data, "cibo", BudgetQuarter, d("2026-12-18"))
	if q == nil || len(q.Periods) != 4 || q.Periods[0].From != d("2025-10-01") || q.Periods[3].To != d("2026-09-30") {
		t.Fatalf("quarters %+v", q)
	}
}

// Issue #138: the history is the budget's periods up to the current one,
// the last n of them, oldest first, with their carry.
func TestBudgetHistory(t *testing.T) {
	b := carryBook() // October 340 €, November 490 € on a 400 € budget
	h := BudgetHistory(b.Data, monthly("cibo", "2026-10-01", true), nil, d("2026-12-18"), 12)
	if len(h) != 3 || h[0].From != d("2026-10-01") || h[1].CarryIn != 6000 || h[2].CarryIn != -3000 || h[2].Status == BudgetClosed {
		t.Fatalf("got %+v", h)
	}
	if h := BudgetHistory(b.Data, monthly("cibo", "2026-10-01", true), nil, d("2026-12-18"), 2); len(h) != 2 || h[0].From != d("2026-11-01") {
		t.Fatalf("last two %+v", h)
	}
}

// The suggestion rounds once, from the exact average (final review).
func TestBudgetSuggestionRoundsOnce(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2024-06-10", -4499, "spesa")
	b.tx("corrente", "2025-06-10", -4500, "spesa")
	s := BudgetSuggestion(b.Data, "cibo", BudgetYear, d("2026-06-18"))
	if s == nil || s.Suggested != 4000 {
		t.Fatalf("got %+v", s)
	}
}

// A movement dated later in the period is a known amount, not a rate to
// extrapolate (issue #145): 120 € on the 20th, seen on the 5th, ends the
// month at 120 €, not 720 €.
func TestBudgetPaceDoesNotExtrapolateFutureMovements(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-20", -12000, "svago")
	def := monthly("svago", "2026-11-01", false, BudgetAmount{From: d("2026-11-01"), Amount: 20000})
	s := one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-11-01"), d("2026-11-05")))
	if s.Spent != 12000 || s.Projected == nil || *s.Projected != 12000 || s.Status != BudgetOnTrack {
		t.Errorf("got %+v", s)
	}
	// Spent up to today is still extrapolated beside it: 30 € by the 5th.
	b.tx("corrente", "2026-11-03", -3000, "svago")
	s = one(t, Budgets(b.Data, []BudgetDef{def}, nil, d("2026-11-01"), d("2026-11-05")))
	if s.Projected == nil || *s.Projected != 12000+18000 {
		t.Errorf("with past spending: %+v", s)
	}
}

// The payments to come are in date order, whatever the order of the series
// (issue #144).
func TestBudgetDueIsSortedByDate(t *testing.T) {
	due := []Due{
		{SeriesID: "assicurazione", CategoryID: "casa", Date: d("2026-11-28"), Amount: -8000},
		{SeriesID: "pulizie", CategoryID: "casa", Date: d("2026-11-12"), Amount: -4000},
		{SeriesID: "affitto", CategoryID: "casa", Date: d("2026-11-03"), Amount: -50000},
	}
	def := monthly("casa", "2026-11-01", false)
	s := one(t, Budgets(newBook().Data, []BudgetDef{def}, due, d("2026-11-01"), d("2026-11-05")))
	if len(s.Due) != 3 || s.Due[0].SeriesID != "affitto" || s.Due[1].SeriesID != "pulizie" || s.Due[2].SeriesID != "assicurazione" {
		t.Errorf("got %+v", s.Due)
	}
}

// Issue #214: the pace projection of a long budget with a large spent on
// its first day does not wrap around int64: it is clamped, and above pace.
func TestBudgetPaceDoesNotOverflow(t *testing.T) {
	s := BudgetStatus{Spent: 20000 * 1_000_000_000_000, Available: 30000 * 1_000_000_000_000}
	all := func(*string) bool { return true }
	pace(&s, Period{d("2026-01-01"), d("2035-12-31")}, d("2026-01-01"), 0, nil, all)
	if s.Projected == nil || *s.Projected != math.MaxInt64 || s.Status != BudgetAbovePace {
		t.Fatalf("got %+v", s)
	}
	// An ordinary month keeps its exact projection: 300,00 in 10 of 30 days.
	s = BudgetStatus{Spent: 30000, Available: 100000}
	pace(&s, Period{d("2026-11-01"), d("2026-11-30")}, d("2026-11-10"), 0, nil, all)
	if *s.Projected != 90000 || s.Status != BudgetOnTrack {
		t.Fatalf("got %+v", s)
	}
}

// Issue #249: a budget over chosen dates has one period; archived before
// its end it has none left, archived after it stays in past months.
func TestBudgetCustomArchived(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-20", -10000, "cibo")
	end := d("2026-12-10")
	c := BudgetDef{ID: "c", CategoryID: "cibo", Period: BudgetCustom, Start: d("2026-11-15"), End: &end, Amounts: []BudgetAmount{{From: d("2026-11-15"), Amount: 5000}}}
	for on, want := range map[string]int{"2026-11-30": 0, "2026-12-10": 0, "2026-12-11": 1} {
		c.ArchivedOn = ptrD(on)
		if got := Budgets(b.Data, []BudgetDef{c}, nil, d("2026-11-01"), d("2026-12-18")); len(got) != want {
			t.Errorf("archived on %s: %+v", on, got)
		}
	}
	// Its own history still shows it.
	c.ArchivedOn = ptrD("2026-11-30")
	if got := BudgetHistory(b.Data, c, nil, d("2026-12-18"), 12); len(got) != 1 || got[0].Spent != 10000 {
		t.Errorf("history: %+v", got)
	}
}
