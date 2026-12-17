package report

import (
	"sort"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// YearReview is a whole year at a glance (issue #235): the figures of the
// other reports for the year, with the same days of the year before.
type YearReview struct {
	Year            int              `json:"year"`
	From            civil.Date       `json:"from"`
	To              civil.Date       `json:"to"`
	Partial         bool             `json:"partial"`
	Previous        YearSpan         `json:"previous"`
	Summary         Summary          `json:"summary"`
	PreviousSummary Summary          `json:"previous_summary"`
	Months          []MonthSummary   `json:"months"`
	NetWorth        YearNetWorth     `json:"net_worth"`
	Categories      []YearCategory   `json:"categories"`
	Investments     *YearInvestments `json:"investments"`
	Recurring       YearRecurring    `json:"recurring"`
	Movements       YearMovements    `json:"movements"`
	Budgets         YearBudgets      `json:"budgets"`
	Cashback        int64            `json:"cashback"`
}

// YearSpan is the dates of the comparison period.
type YearSpan struct {
	From civil.Date `json:"from"`
	To   civil.Date `json:"to"`
}

// YearNetWorth is the net worth at the end of the day before the year and
// at its end.
type YearNetWorth struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

// YearCategory is a top-level category (nil: the uncategorised) that was an
// expense in the year or the one before: what it took, net of refunds,
// positive.
type YearCategory struct {
	CategoryID *string `json:"category_id"`
	Spent      int64   `json:"spent"`
	Previous   int64   `json:"previous"`
}

// YearInvestments is the year's entry of the investment returns, for all
// accounts together and each one.
type YearInvestments struct {
	PaidIn   int64               `json:"paid_in"`
	Gain     int64               `json:"gain"`
	ReturnBP *int                `json:"return_bp"`
	Fees     int64               `json:"fees"`
	Accounts []YearAccountReturn `json:"accounts"`
}

// YearAccountReturn is one investment account's year.
type YearAccountReturn struct {
	AccountID string `json:"account_id"`
	Gain      int64  `json:"gain"`
	ReturnBP  *int   `json:"return_bp"`
}

// YearRecurring is what the series cost: the counted expenses they posted.
// New is the series whose first posting ever falls in the year, in the
// order they started.
type YearRecurring struct {
	Total  int64        `json:"total"`
	Series []SeriesCost `json:"series"`
	New    []string     `json:"new"`
}

// SeriesCost is what one series took in the year, positive.
type SeriesCost struct {
	SeriesID string `json:"series_id"`
	Total    int64  `json:"total"`
}

// YearMovements: how many movements were entered (a transfer once), how
// many merchants they name, and the three with most expenses.
type YearMovements struct {
	Count        int             `json:"count"`
	Merchants    int             `json:"merchants"`
	TopMerchants []MerchantTotal `json:"top_merchants"`
}

// YearBudgets lists the category budgets with a period in the year.
type YearBudgets struct {
	Items []YearBudget `json:"items"`
}

// YearBudget: how many of its periods touch the year, and how many of them
// ended (or, the current one, are now) over what was available.
type YearBudget struct {
	BudgetID string `json:"budget_id"`
	Periods  int    `json:"periods"`
	Over     int    `json:"over"`
}

// YearPeriods is the period of the review, the whole year or up to today
// for the current one (partial), and the same days one year earlier; 29
// February becomes 28 February.
func YearPeriods(year int, today civil.Date) (cur, prev Period, partial bool) {
	cur = Period{civil.New(year, time.January, 1), civil.New(year, time.December, 31)}
	if today < cur.To {
		cur.To, partial = today, true
	}
	_, m, day := cur.To.YMD()
	if m == time.February && day == 29 {
		day = 28
	}
	prev = Period{civil.New(year-1, time.January, 1), civil.New(year-1, m, day)}
	return cur, prev, partial
}

// Year computes the review of a year; today bounds the current one. The
// budgets read all of d, as a budget's history does (its current period
// counts movements dated after today); every other figure only what is
// dated up to today.
func Year(all Data, defs []BudgetDef, due []Due, year int, today civil.Date) YearReview {
	cur, prev, partial := YearPeriods(year, today)
	d := all.upTo(today)
	y := YearReview{
		Year: year, From: cur.From, To: cur.To, Partial: partial, Previous: YearSpan(prev),
		Summary: Summarise(d, cur), PreviousSummary: Summarise(d, prev),
		Months: SummariseMonths(d, cur), Categories: yearCategories(d, cur, prev),
		Investments: yearInvestments(d, year, today), Recurring: yearRecurring(d, cur),
		Movements: yearMovements(d, cur), Budgets: YearBudgets{Items: yearBudgets(all, defs, due, cur, today)},
	}
	if y.Months == nil {
		y.Months = []MonthSummary{}
	}
	for _, v := range AccountValues(d, cur) {
		y.NetWorth.Start += v.Start
		y.NetWorth.End += v.End
	}
	cashback := map[string]bool{}
	for _, c := range d.Categories {
		if c.SystemKey == ledger.KeyCashback {
			cashback[c.ID] = true
		}
	}
	for _, t := range d.Transactions {
		if cur.has(t.Date) && t.TransferID == nil && t.CategoryID != nil && cashback[*t.CategoryID] {
			y.Cashback += t.Amount
		}
	}
	return y
}

// upTo is the data without what is dated after a day.
func (d Data) upTo(day civil.Date) Data {
	out := d
	out.Transactions, out.Transfers, out.Valuations = nil, nil, nil
	for _, t := range d.Transactions {
		if t.Date <= day {
			out.Transactions = append(out.Transactions, t)
		}
	}
	for _, t := range d.Transfers {
		if t.Date <= day {
			out.Transfers = append(out.Transfers, t)
		}
	}
	for _, v := range d.Valuations {
		if v.Date <= day {
			out.Valuations = append(out.Valuations, v)
		}
	}
	return out
}

// yearCategories: the top-level rows of Categories in both periods.
func yearCategories(d Data, cur, prev Period) []YearCategory {
	out := []YearCategory{}
	at := map[string]int{}
	add := func(rows []CategoryRow, previous bool) {
		for _, r := range rows {
			if r.ParentID != nil || r.Net >= 0 {
				continue
			}
			k := key(r.CategoryID)
			i, ok := at[k]
			if !ok {
				i = len(out)
				at[k] = i
				out = append(out, YearCategory{CategoryID: r.CategoryID})
			}
			if previous {
				out[i].Previous = -r.Net
			} else {
				out[i].Spent = -r.Net
			}
		}
	}
	add(Categories(d, cur, ""), false)
	add(Categories(d, prev, ""), true)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Spent != out[j].Spent {
			return out[i].Spent > out[j].Spent
		}
		return out[i].Previous > out[j].Previous
	})
	return out
}

// yearInvestments is nil when no investment account has the year.
func yearInvestments(d Data, year int, today civil.Date) *YearInvestments {
	of := func(r AccountReturn) (YearReturn, bool) {
		for _, y := range r.Years {
			if y.Year == year {
				return y, true
			}
		}
		return YearReturn{}, false
	}
	all, ok := of(ReturnsAll(d, today))
	if !ok {
		return nil
	}
	out := &YearInvestments{PaidIn: all.NetPaidIn, Gain: all.Gain, ReturnBP: all.ReturnBP, Fees: all.Fees, Accounts: []YearAccountReturn{}}
	for _, a := range d.Accounts {
		if a.Kind != ledger.Investment {
			continue
		}
		if y, ok := of(Returns(d, a.ID, today)); ok {
			out.Accounts = append(out.Accounts, YearAccountReturn{AccountID: a.ID, Gain: y.Gain, ReturnBP: y.ReturnBP})
		}
	}
	sort.SliceStable(out.Accounts, func(i, j int) bool { return out.Accounts[i].Gain > out.Accounts[j].Gain })
	return out
}

// yearRecurring sums the counted transactions each series posted in the
// period; a series that took money (a negative sum) is listed.
func yearRecurring(d Data, p Period) YearRecurring {
	counts := d.counter()
	sums := map[string]int64{}
	first := map[string]civil.Date{}
	for _, t := range d.Transactions {
		if t.SeriesID == nil {
			continue
		}
		id := *t.SeriesID
		if f, ok := first[id]; !ok || t.Date < f {
			first[id] = t.Date
		}
		if p.has(t.Date) && counts(t) {
			sums[id] += t.Amount
		}
	}
	r := YearRecurring{Series: []SeriesCost{}, New: []string{}}
	for id, sum := range sums {
		if sum < 0 {
			r.Series = append(r.Series, SeriesCost{SeriesID: id, Total: -sum})
			r.Total -= sum
		}
	}
	sort.Slice(r.Series, func(i, j int) bool {
		a, b := r.Series[i], r.Series[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.SeriesID < b.SeriesID
	})
	for _, s := range r.Series {
		if p.has(first[s.SeriesID]) {
			r.New = append(r.New, s.SeriesID)
		}
	}
	sort.SliceStable(r.New, func(i, j int) bool { return first[r.New[i]] < first[r.New[j]] })
	return r
}

// yearMovements counts the transactions of the period, a transfer once,
// and the merchants they name.
func yearMovements(d Data, p Period) YearMovements {
	m := YearMovements{TopMerchants: []MerchantTotal{}}
	merchants := map[string]bool{}
	for _, t := range d.Transactions {
		if !p.has(t.Date) || t.TransferID != nil {
			continue
		}
		m.Count++
		if t.MerchantID != nil {
			merchants[*t.MerchantID] = true
		}
	}
	for _, tr := range d.Transfers {
		if p.has(tr.Date) {
			m.Count++
		}
	}
	m.Merchants = len(merchants)
	for _, mt := range Movements(d, p, MovementFilter{Kind: "expenses"}).Merchants {
		if mt.MerchantID != nil && mt.Count > 0 {
			m.TopMerchants = append(m.TopMerchants, mt)
		}
	}
	sort.SliceStable(m.TopMerchants, func(i, j int) bool {
		a, b := m.TopMerchants[i], m.TopMerchants[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Total > b.Total
	})
	if len(m.TopMerchants) > 3 {
		m.TopMerchants = m.TopMerchants[:3]
	}
	return m
}

// yearBudgets walks the months of the period and keeps each budget period
// once; a budget without one in the period is left out. Budgets are in
// the order of defs.
func yearBudgets(d Data, defs []BudgetDef, due []Due, p Period, today civil.Date) []YearBudget {
	out := []YearBudget{}
	at := map[string]int{}
	seen := map[string]bool{}
	for month := p.From; month <= p.To; month = month.AddMonths(1, 1) {
		for _, s := range Budgets(d, defs, due, month, today) {
			k := s.BudgetID + s.From.String()
			if seen[k] {
				continue
			}
			seen[k] = true
			i, ok := at[s.BudgetID]
			if !ok {
				i = len(out)
				at[s.BudgetID] = i
				out = append(out, YearBudget{BudgetID: s.BudgetID})
			}
			out[i].Periods++
			if s.Left < 0 {
				out[i].Over++
			}
		}
	}
	order := map[string]int{}
	for i, def := range defs {
		order[def.ID] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].BudgetID] < order[out[j].BudgetID] })
	return out
}
