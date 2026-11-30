package report

import (
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Point is the net worth at the end of a day, and its cash and investment
// parts.
type Point struct {
	Date       civil.Date `json:"date"`
	Value      int64      `json:"value"`
	Cash       int64      `json:"cash"`
	Investment int64      `json:"investment"`
}

// Sampling thresholds: daily up to 92 days, weekly up to two years, monthly
// beyond.
const (
	dailyUpTo  = 92
	weeklyUpTo = 731
)

// SampleDates returns the days a range is sampled on: every day, the end of
// every week (Sunday) or the end of every month, the last one clipped to
// the end of the range.
func SampleDates(p Period) []civil.Date {
	days := civil.DaysBetween(p.From, p.To) + 1
	var out []civil.Date
	switch {
	case days <= dailyUpTo:
		for d := p.From; d <= p.To; d = d.AddDays(1) {
			out = append(out, d)
		}
	case days <= weeklyUpTo:
		d := p.From
		for d.Weekday() != 0 {
			d = d.AddDays(1)
		}
		for ; d < p.To; d = d.AddDays(7) {
			out = append(out, d)
		}
		out = append(out, p.To)
	default:
		for d := civil.EndOfMonth(p.From); d < p.To; d = civil.EndOfMonth(d.AddDays(1)) {
			out = append(out, d)
		}
		out = append(out, p.To)
	}
	return out
}

// accountHistory is the flows and valuations of one account, indexed once
// so that its value on any day is a binary search, not a pass over its
// history.
type accountHistory struct {
	acc Account
	// flows are the account's transactions by date; sums[i] is the total of
	// flows[:i].
	flows []ledger.Flow
	sums  []int64
	// vals are the valuations by date.
	vals []ledger.Valuation
	// paidIn are the flows that crossed the account's border (transfer
	// legs), by date.
	paidIn []ledger.Flow
}

// histories indexes every account of d, in the order of d.Accounts.
func histories(d Data) []accountHistory {
	idx := map[string]int{}
	out := make([]accountHistory, len(d.Accounts))
	for i, a := range d.Accounts {
		idx[a.ID] = i
		out[i].acc = a
	}
	for _, t := range d.Transactions {
		if i, ok := idx[t.AccountID]; ok {
			f := ledger.Flow{Date: t.Date, Amount: t.Amount}
			out[i].flows = append(out[i].flows, f)
			if paidIn(t) {
				out[i].paidIn = append(out[i].paidIn, f)
			}
		}
	}
	for _, v := range d.Valuations {
		if i, ok := idx[v.AccountID]; ok {
			out[i].vals = append(out[i].vals, ledger.Valuation{Date: v.Date, Value: v.Value})
		}
	}
	for i := range out {
		h := &out[i]
		sort.SliceStable(h.flows, func(a, b int) bool { return h.flows[a].Date < h.flows[b].Date })
		sort.SliceStable(h.paidIn, func(a, b int) bool { return h.paidIn[a].Date < h.paidIn[b].Date })
		sort.SliceStable(h.vals, func(a, b int) bool { return h.vals[a].Date < h.vals[b].Date })
		h.sums = make([]int64, len(h.flows)+1)
		for j, f := range h.flows {
			h.sums[j+1] = h.sums[j] + f.Amount
		}
	}
	return out
}

// flowsUpTo is the total of the flows dated on or before day.
func (h accountHistory) flowsUpTo(day civil.Date) int64 {
	return h.sums[sort.Search(len(h.flows), func(i int) bool { return h.flows[i].Date > day })]
}

// value is ledger.Value of the account on a day: the latest valuation on
// or before it plus the flows after that valuation, or, without one, the
// opening balance (from the opening date) plus the flows.
func (h accountHistory) value(on civil.Date) (int64, *civil.Date) {
	if h.acc.Kind == ledger.Investment {
		if i := sort.Search(len(h.vals), func(i int) bool { return h.vals[i].Date > on }); i > 0 {
			v := h.vals[i-1]
			return v.Value + h.flowsUpTo(on) - h.flowsUpTo(v.Date), &v.Date
		}
	}
	var total int64
	if on >= h.acc.OpeningDate {
		total = h.acc.OpeningBalance
	}
	return total + h.flowsUpTo(on), nil
}

// NetWorth is the sum of every account's value on each sample date,
// archived accounts included.
func NetWorth(d Data, p Period) []Point {
	hs := histories(d)
	dates := SampleDates(p)
	out := make([]Point, len(dates))
	for i, day := range dates {
		out[i].Date = day
		for _, h := range hs {
			v, _ := h.value(day)
			out[i].Value += v
			if h.acc.Kind == ledger.Investment {
				out[i].Investment += v
			} else {
				out[i].Cash += v
			}
		}
	}
	return out
}

// AccountValue is an account's value before a period and at its end, and
// how it changed in between (issue #17). ChangeBP is, for a cash account,
// the change over the absolute starting balance (so a credit card whose
// debt grew goes down); for an investment account, its return over the
// period with the Modified Dietz method, so money paid in is not growth.
// It is nil when there is nothing to compare with.
type AccountValue struct {
	AccountID string `json:"account_id"`
	Start     int64  `json:"start"`
	End       int64  `json:"end"`
	ChangeBP  *int   `json:"change_bp"`
}

// AccountValues returns, for every account, its value at the end of the day
// before the period and at the end of the period, and its change.
func AccountValues(d Data, p Period) []AccountValue {
	hs := histories(d)
	out := make([]AccountValue, len(hs))
	for i, h := range hs {
		start, _ := h.value(p.From.AddDays(-1))
		end, _ := h.value(p.To)
		v := AccountValue{AccountID: h.acc.ID, Start: start, End: end}
		if h.acc.Kind == ledger.Investment {
			v.ChangeBP = periodReturnBP(h, p)
		} else if start != 0 {
			v.ChangeBP = ratioBP(end-start, abs(start))
		}
		out[i] = v
	}
	return out
}

// periodReturnBP is the Modified Dietz return of an investment account over
// p (see Returns): the money that crossed its border through transfers is
// paid in, weighted by the days it stayed, and so is an opening balance
// inside the period, from its date.
func periodReturnBP(h accountHistory, p Period) *int {
	return h.dietz(h.paidIn, p).bp
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
