package report

import (
	"sort"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// YearsReview puts whole years side by side (issue #272), the current one
// up to today. Every figure is the one Year gives for that year.
type YearsReview struct {
	From    civil.Date `json:"from"`
	To      civil.Date `json:"to"`
	Partial bool       `json:"partial"`
	// Compare is the first and the last whole year of the window, nil when
	// there are not two: a year under way, or one the first account was
	// opened in, would look like a drop or a rise.
	Compare *YearsSpan `json:"compare"`
	// Summary is the sum of the years'. A refund that came a year later is
	// income of a category in that year, as each year's own report shows it.
	Summary    Summary         `json:"summary"`
	Years      []YearColumn    `json:"years"`
	NetWorth   YearsNetWorth   `json:"net_worth"`
	Categories []YearsCategory `json:"categories"`
}

// YearsSpan is two years of the window.
type YearsSpan struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// YearColumn is one year; NetWorth is at its end. Investments is nil when
// no investment account has the year.
type YearColumn struct {
	Year        int               `json:"year"`
	From        civil.Date        `json:"from"`
	To          civil.Date        `json:"to"`
	Partial     bool              `json:"partial"`
	Summary     Summary           `json:"summary"`
	NetWorth    int64             `json:"net_worth"`
	Investments *YearsInvestments `json:"investments"`
}

// YearsInvestments is the return of all the investment accounts in a year.
type YearsInvestments struct {
	Gain     int64 `json:"gain"`
	ReturnBP *int  `json:"return_bp"`
}

// YearsNetWorth is where the net worth comes from:
// End = Start + what was put aside + Opening + Gain − Fees.
type YearsNetWorth struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
	// Opening is the opening balances of the accounts opened in the window.
	Opening int64 `json:"opening"`
	// Gain is what the investments gained, Fees their management costs,
	// which are not among the expenses.
	Gain int64 `json:"gain"`
	Fees int64 `json:"fees"`
}

// YearsCategory is what a top-level category (nil: uncategorised) took each
// year, net of refunds; 0 in a year it was not an expense.
type YearsCategory struct {
	CategoryID *string `json:"category_id"`
	Spent      []int64 `json:"spent"`
	Total      int64   `json:"total"`
}

// Years computes the review of the years from–to; today bounds the current
// one, and what is dated after it is left out.
func Years(all Data, from, to int, today civil.Date) YearsReview {
	d := all.upTo(today)
	window := Period{From: civil.New(from, time.January, 1), To: min(civil.New(to, time.December, 31), today)}
	out := YearsReview{
		From: window.From, To: window.To, Partial: window.To < civil.New(to, time.December, 31),
		Years: []YearColumn{}, Categories: []YearsCategory{},
	}

	returns := map[int]YearReturn{}
	for _, r := range ReturnsAll(d, today).Years {
		returns[r.Year] = r
	}
	at := map[string]int{}
	for year := from; year <= to; year++ {
		p := Period{From: civil.New(year, time.January, 1), To: min(civil.New(year, time.December, 31), today)}
		col := YearColumn{Year: year, From: p.From, To: p.To, Partial: p.To < civil.New(year, time.December, 31), Summary: Summarise(d, p)}
		for _, v := range AccountValues(d, p) {
			col.NetWorth += v.End
			if year == from {
				out.NetWorth.Start += v.Start
			}
		}
		out.NetWorth.End = col.NetWorth
		if r, ok := returns[year]; ok {
			col.Investments = &YearsInvestments{Gain: r.Gain, ReturnBP: r.ReturnBP}
			out.NetWorth.Gain += r.Gain
		}
		out.Years = append(out.Years, col)
		out.Summary.add(col.Summary)
		for _, r := range Categories(d, p, "") {
			if r.ParentID != nil || r.Net >= 0 {
				continue
			}
			i, ok := at[key(r.CategoryID)]
			if !ok {
				i = len(out.Categories)
				at[key(r.CategoryID)] = i
				out.Categories = append(out.Categories, YearsCategory{CategoryID: r.CategoryID, Spent: make([]int64, to-from+1)})
			}
			out.Categories[i].Spent[year-from] = -r.Net
			out.Categories[i].Total -= r.Net
		}
	}
	sort.SliceStable(out.Categories, func(i, j int) bool { return out.Categories[i].Total > out.Categories[j].Total })

	out.NetWorth.Fees = investmentFees(d, window)
	for _, a := range d.Accounts {
		if window.has(a.OpeningDate) {
			out.NetWorth.Opening += a.OpeningBalance
		}
	}
	out.Compare = wholeYears(d, out.Years)
	return out
}

// add adds the amounts of another period to s and works its shares out anew.
func (s *Summary) add(o Summary) {
	s.Income += o.Income
	s.Expenses += o.Expenses
	s.Invested += o.Invested
	s.InvestmentFees += o.InvestmentFees
	s.PutAside += o.PutAside
	s.LeftOver += o.LeftOver
	s.PutAsideBP = ratioBP(s.PutAside, s.Income)
	s.LeftOverBP = ratioBP(s.LeftOver, s.Income)
}

// wholeYears is the first and the last of the years that are over and that
// found the first account already open on their 1 January.
func wholeYears(d Data, years []YearColumn) *YearsSpan {
	if len(d.Accounts) == 0 {
		return nil
	}
	first := d.Accounts[0].OpeningDate
	for _, a := range d.Accounts {
		first = min(first, a.OpeningDate)
	}
	var span *YearsSpan
	for _, y := range years {
		if y.Partial || y.From < first {
			continue
		}
		if span == nil {
			span = &YearsSpan{From: y.Year}
		}
		span.To = y.Year
	}
	if span == nil || span.From == span.To {
		return nil
	}
	return span
}
