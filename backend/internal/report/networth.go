package report

import (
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

// accountHistory groups the flows and valuations of every account.
type accountHistory struct {
	acc   Account
	flows []ledger.Flow
	vals  []ledger.Valuation
}

func histories(d Data) []accountHistory {
	idx := map[string]int{}
	out := make([]accountHistory, len(d.Accounts))
	for i, a := range d.Accounts {
		idx[a.ID] = i
		out[i].acc = a
	}
	for _, t := range d.Transactions {
		if i, ok := idx[t.AccountID]; ok {
			out[i].flows = append(out[i].flows, ledger.Flow{Date: t.Date, Amount: t.Amount})
		}
	}
	for _, v := range d.Valuations {
		if i, ok := idx[v.AccountID]; ok {
			out[i].vals = append(out[i].vals, ledger.Valuation{Date: v.Date, Value: v.Value})
		}
	}
	return out
}

func (h accountHistory) value(on civil.Date) (int64, *civil.Date) {
	return ledger.Value(ledger.Account{Kind: h.acc.Kind, OpeningDate: h.acc.OpeningDate, OpeningBalance: h.acc.OpeningBalance}, h.vals, h.flows, on)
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

// AccountValue is an account's value before a period and at its end.
type AccountValue struct {
	AccountID string `json:"account_id"`
	Start     int64  `json:"start"`
	End       int64  `json:"end"`
}

// AccountValues returns, for every account, its value at the end of the day
// before the period and at the end of the period.
func AccountValues(d Data, p Period) []AccountValue {
	hs := histories(d)
	out := make([]AccountValue, len(hs))
	for i, h := range hs {
		start, _ := h.value(p.From.AddDays(-1))
		end, _ := h.value(p.To)
		out[i] = AccountValue{AccountID: h.acc.ID, Start: start, End: end}
	}
	return out
}
