package report

import (
	"math/big"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// Budget periods (issue #135).
const (
	BudgetMonth   = "month"
	BudgetQuarter = "quarter"
	BudgetYear    = "year"
	BudgetCustom  = "custom"
)

// Budget states: the period containing today is on track, above its pace
// or over; a past one is closed.
const (
	BudgetOnTrack   = "on_track"
	BudgetAbovePace = "above_pace"
	BudgetOver      = "over"
	BudgetClosed    = "closed"
)

// BudgetAmount is the amount of a budget from a period on. ResetCarry
// makes the carry into that period zero.
type BudgetAmount struct {
	From       civil.Date `json:"from"`
	Amount     int64      `json:"amount"`
	ResetCarry bool       `json:"reset_carry"`
}

// BudgetDef is what reports need of a category budget. A custom budget
// covers Start to End once; the others repeat from Start. An archived one
// stops before the period it was archived in.
type BudgetDef struct {
	ID         string
	CategoryID string
	Period     string
	Start      civil.Date
	End        *civil.Date
	Carry      bool
	Amounts    []BudgetAmount
	ArchivedOn *civil.Date
}

// Due is an occurrence of an expense series that will certainly go out and
// is not a transaction yet: upcoming, or due and waiting. Amount is signed
// like a transaction's.
type Due struct {
	SeriesID    string     `json:"series_id"`
	CategoryID  string     `json:"category_id"`
	Description string     `json:"description"`
	Date        civil.Date `json:"date"`
	Amount      int64      `json:"amount"`
}

// BudgetStatus is a budget over the period that contains a month. Spent is
// net of refunds and can be negative. The pace fields are set only for the
// period containing today: ElapsedBP is the share of its days gone,
// today included; Upcoming and Due what the series will still take;
// Projected the spending at the period's end, recurring payments counted
// once and the rest extrapolated.
type BudgetStatus struct {
	BudgetID  string     `json:"budget_id"`
	From      civil.Date `json:"from"`
	To        civil.Date `json:"to"`
	Amount    int64      `json:"amount"`
	CarryIn   int64      `json:"carry_in"`
	Available int64      `json:"available"`
	Spent     int64      `json:"spent"`
	Left      int64      `json:"left"`
	ElapsedBP *int       `json:"elapsed_bp"`
	Upcoming  int64      `json:"upcoming"`
	Due       []Due      `json:"due"`
	Projected *int64     `json:"projected"`
	Status    string     `json:"status"`
}

// periodOf is the repeating period of the kind that contains a date.
func periodOf(kind string, date civil.Date) Period {
	y, m, _ := date.YMD()
	switch kind {
	case BudgetQuarter:
		first := civil.New(y, (m-1)/3*3+1, 1)
		return Period{first, civil.EndOfMonth(civil.New(y, (m-1)/3*3+3, 1))}
	case BudgetYear:
		return Period{civil.StartOfYear(date), civil.EndOfYear(date)}
	default:
		return Period{civil.StartOfMonth(date), civil.EndOfMonth(date)}
	}
}

// IsPeriodStart says whether a date starts a period of the kind; any date
// starts a custom one.
func IsPeriodStart(kind string, date civil.Date) bool {
	return kind == BudgetCustom || periodOf(kind, date).From == date
}

// BudgetPeriod is the budget's period that contains the month starting
// at month (for a custom budget, its dates when they overlap the month),
// and whether the budget has one.
func BudgetPeriod(def BudgetDef, month civil.Date) (Period, bool) {
	if def.Period == BudgetCustom {
		if def.End == nil || def.Start > civil.EndOfMonth(month) || *def.End < month {
			return Period{}, false
		}
		// Its one period: archived before it was over, there is none left
		// (issue #249).
		if def.ArchivedOn != nil && *def.ArchivedOn <= *def.End {
			return Period{}, false
		}
		return Period{def.Start, *def.End}, true
	}
	p := periodOf(def.Period, month)
	if p.From < def.Start {
		return Period{}, false
	}
	if def.ArchivedOn != nil && p.From >= periodOf(def.Period, *def.ArchivedOn).From {
		return Period{}, false
	}
	return p, true
}

// amountAt is the amount entry in force for the period starting at from.
func (def BudgetDef) amountAt(from civil.Date) BudgetAmount {
	var cur BudgetAmount
	for _, a := range def.Amounts {
		if a.From <= from && a.From >= cur.From {
			cur = a
		}
	}
	return cur
}

// Budgets computes every budget that has a period containing month (the
// first day of a month), skipping periods that start after today.
func Budgets(d Data, defs []BudgetDef, due []Due, month, today civil.Date) []BudgetStatus {
	counts := d.counter()
	t := newTree(d.Categories)
	out := []BudgetStatus{}
	for _, def := range defs {
		p, ok := BudgetPeriod(def, month)
		if !ok || p.From > today {
			continue
		}
		in := func(c *string) bool {
			return c != nil && (*c == def.CategoryID || t.parent[*c] == def.CategoryID)
		}
		// spent and known of every period from the first to p, by start:
		// known is what the pace adds as it is instead of extrapolating it,
		// payments of a series and movements dated after today (issue #145).
		spent, known := map[civil.Date]int64{}, map[civil.Date]int64{}
		for _, tx := range d.Transactions {
			if tx.Date < def.Start || tx.Date > p.To || !in(tx.CategoryID) || !counts(tx) {
				continue
			}
			start := p.From
			if def.Period != BudgetCustom {
				start = periodOf(def.Period, tx.Date).From
			} else if tx.Date < p.From {
				continue
			}
			spent[start] -= tx.Amount
			if tx.Recurring || tx.Date > today {
				known[start] -= tx.Amount
			}
		}
		s := BudgetStatus{BudgetID: def.ID, From: p.From, To: p.To, Due: []Due{}}
		// Walk the periods from the first: each one's carry is what the
		// previous one left.
		var carry int64
		cur := def.Start
		for {
			a := def.amountAt(cur)
			// A reset zeroes the carry into the period of its own entry only.
			if !def.Carry || (a.ResetCarry && a.From == cur) {
				carry = 0
			}
			s.Amount, s.CarryIn, s.Available, s.Spent = a.Amount, carry, a.Amount+carry, spent[cur]
			if cur >= p.From {
				break
			}
			carry = s.Available - s.Spent
			cur = periodOf(def.Period, cur).To.AddDays(1)
		}
		s.Left = s.Available - s.Spent
		s.Status = BudgetClosed
		if p.To >= today {
			pace(&s, p, today, known[p.From], due, in)
		}
		out = append(out, s)
	}
	return out
}

// pace fills the pace fields of the period containing today; known is the
// part of spent that is not extrapolated.
func pace(s *BudgetStatus, p Period, today civil.Date, known int64, due []Due, in func(*string) bool) {
	for _, x := range due {
		if x.Date >= p.From && x.Date <= p.To && in(&x.CategoryID) {
			s.Upcoming -= x.Amount
			s.Due = append(s.Due, x)
		}
	}
	// The series come one by one: the payments to come read by date (issue #144).
	sort.SliceStable(s.Due, func(i, j int) bool { return s.Due[i].Date < s.Due[j].Date })
	days := int64(civil.DaysBetween(p.From, p.To) + 1)
	gone := int64(civil.DaysBetween(p.From, today) + 1)
	s.ElapsedBP = ratioBP(gone, days)
	// On big integers: a long period with a large spent on its first days
	// would wrap around int64 (issue #214); the result is clamped.
	extra := divRoundBig(mul(s.Spent-known, days), gone)
	extra.Add(extra, big.NewInt(known))
	projected := clampInt64(extra.Add(extra, big.NewInt(s.Upcoming)))
	s.Projected = &projected
	switch {
	case s.Spent > s.Available:
		s.Status = BudgetOver
	case projected > s.Available:
		s.Status = BudgetAbovePace
	default:
		s.Status = BudgetOnTrack
	}
}

// divRound divides rounding half away from zero.
func divRound(a, b int64) int64 {
	q, r := a/b, a%b
	if 2*abs(r) >= b {
		if a < 0 {
			return q - 1
		}
		return q + 1
	}
	return q
}

// PeriodSpent is what a category spent over one period.
type PeriodSpent struct {
	From  civil.Date `json:"from"`
	To    civil.Date `json:"to"`
	Spent int64      `json:"spent"`
}

// Suggestion is the amount a new budget could start from (issue #138):
// the average of the last complete periods, rounded to 10 €.
type Suggestion struct {
	Periods   []PeriodSpent `json:"periods"`
	Average   int64         `json:"average"`
	Min       int64         `json:"min"`
	Max       int64         `json:"max"`
	Suggested int64         `json:"suggested"`
}

// suggestionPeriods is how many past periods a suggestion looks at.
var suggestionPeriods = map[string]int{BudgetMonth: 6, BudgetQuarter: 4, BudgetYear: 2}

// BudgetSuggestion averages what a category (with its subcategories, net
// of refunds) spent in the periods before the one containing today; nil
// for a custom period or a category that spent nothing in them.
func BudgetSuggestion(d Data, categoryID, period string, today civil.Date) *Suggestion {
	n, ok := suggestionPeriods[period]
	if !ok {
		return nil
	}
	ps := make([]PeriodSpent, n)
	start := periodOf(period, today).From
	for i := n - 1; i >= 0; i-- {
		p := periodOf(period, start.AddDays(-1))
		ps[i] = PeriodSpent{From: p.From, To: p.To}
		start = p.From
	}
	counts := d.counter()
	t := newTree(d.Categories)
	found := false
	for _, tx := range d.Transactions {
		if tx.CategoryID == nil || (*tx.CategoryID != categoryID && t.parent[*tx.CategoryID] != categoryID) || !counts(tx) {
			continue
		}
		for i := range ps {
			if tx.Date >= ps[i].From && tx.Date <= ps[i].To {
				ps[i].Spent -= tx.Amount
				found = true
			}
		}
	}
	if !found {
		return nil
	}
	s := &Suggestion{Periods: ps, Min: ps[0].Spent, Max: ps[0].Spent}
	var sum int64
	for _, p := range ps {
		sum += p.Spent
		s.Min, s.Max = min(s.Min, p.Spent), max(s.Max, p.Spent)
	}
	s.Average = divRound(sum, int64(n))
	// Rounded once, from the exact average, to 10 €.
	s.Suggested = max(0, divRound(sum, int64(n)*1000)*1000)
	return s
}

// BudgetHistory is the budget's periods up to the one containing today
// (or the last before it was archived, or its only one when custom), the
// last n of them, oldest first (issue #138).
func BudgetHistory(d Data, def BudgetDef, due []Due, today civil.Date, n int) []BudgetStatus {
	if def.Period == BudgetCustom {
		def.ArchivedOn = nil // its own history shows it all the same
		return Budgets(d, []BudgetDef{def}, due, civil.StartOfMonth(def.Start), today)
	}
	var starts []civil.Date
	for p := def.Start; p <= today; p = periodOf(def.Period, p).To.AddDays(1) {
		if _, ok := BudgetPeriod(def, p); !ok {
			break
		}
		starts = append(starts, p)
	}
	if len(starts) > n {
		starts = starts[len(starts)-n:]
	}
	out := []BudgetStatus{}
	for _, p := range starts {
		out = append(out, Budgets(d, []BudgetDef{def}, due, p, today)...)
	}
	return out
}
