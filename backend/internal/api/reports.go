package api

import (
	"net/http"
	"strconv"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// maxReportDays bounds a report's range (about 50 years).
const maxReportDays = 18300

// period reads from and to, the current month by default.
func (a *api) period(r *http.Request) (report.Period, error) {
	today := a.today()
	return dateRange(r, report.Period{From: civil.StartOfMonth(today), To: civil.EndOfMonth(today)}, maxReportDays, true)
}

// dateRange reads the query's from and to, those of def when absent. A date
// that does not parse is invalid for its field; when ordered, a to before
// from is before_from; a range longer than maxDays is range_too_long, both
// on to.
func dateRange(r *http.Request, def report.Period, maxDays int, ordered bool) (report.Period, error) {
	var fs []FieldError
	from := dateParam(r, "from", &fs)
	to := dateParam(r, "to", &fs)
	if len(fs) > 0 {
		return report.Period{}, invalid(fs...)
	}
	p := def
	if from != nil {
		p.From = *from
	}
	if to != nil {
		p.To = *to
	}
	if ordered && p.To < p.From {
		return p, invalid(field("to", "before_from"))
	}
	if civil.DaysBetween(p.From, p.To) > maxDays {
		return p, invalid(field("to", "range_too_long"))
	}
	return p, nil
}

func (a *api) reportData(r *http.Request, c *Caller, to civil.Date) (report.Data, error) {
	return a.store.LoadReportData(r.Context(), c.UserID(), to)
}

func (a *api) reportSummary(w http.ResponseWriter, r *http.Request, c *Caller) error {
	p, err := a.period(r)
	if err != nil {
		return err
	}
	d, err := a.reportData(r, c, p.To)
	if err != nil {
		return err
	}
	out := map[string]any{"from": p.From, "to": p.To, "summary": report.Summarise(d, p)}
	switch r.URL.Query().Get("by") {
	case "":
	case "month":
		out["months"] = report.SummariseMonths(d, p)
	default:
		return invalid(field("by", "invalid"))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) reportCategories(w http.ResponseWriter, r *http.Request, c *Caller) error {
	p, err := a.period(r)
	if err != nil {
		return err
	}
	by := r.URL.Query().Get("by")
	if by != "" && by != "month" && by != "year" {
		return invalid(field("by", "invalid"))
	}
	d, err := a.reportData(r, c, p.To)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": p.From, "to": p.To, "items": report.Categories(d, p, by)})
	return nil
}

// reportMovements is the analysis of a period's expenses or income, with
// the list's filters (issue #180).
func (a *api) reportMovements(w http.ResponseWriter, r *http.Request, c *Caller) error {
	p, err := a.period(r)
	if err != nil {
		return err
	}
	var fs []FieldError
	m := movementParams(r, &fs)
	f := report.MovementFilter{Kind: r.URL.Query().Get("kind"), Account: m.Account, Category: m.Category, Merchant: m.Merchant,
		Event: m.Event, AmountMin: m.AmountMin, AmountMax: m.AmountMax, Origin: m.Origin}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	switch f.Kind {
	case "":
		f.Kind = "expenses"
	case "expenses", "income":
	default:
		return invalid(field("kind", "invalid"))
	}
	d, err := a.reportData(r, c, p.To)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		From civil.Date `json:"from"`
		To   civil.Date `json:"to"`
		Kind string     `json:"kind"`
		report.MovementReport
	}{p.From, p.To, f.Kind, report.Movements(d, p, f)})
	return nil
}

func (a *api) reportCashflow(w http.ResponseWriter, r *http.Request, c *Caller) error {
	p, err := a.period(r)
	if err != nil {
		return err
	}
	d, err := a.reportData(r, c, p.To)
	if err != nil {
		return err
	}
	sk := report.Cashflow(d, p)
	writeJSON(w, http.StatusOK, map[string]any{"from": p.From, "to": p.To, "summary": report.Summarise(d, p), "nodes": sk.Nodes, "links": sk.Links})
	return nil
}

func (a *api) reportNetWorth(w http.ResponseWriter, r *http.Request, c *Caller) error {
	p, err := a.period(r)
	if err != nil {
		return err
	}
	d, err := a.reportData(r, c, p.To)
	if err != nil {
		return err
	}
	if only := r.URL.Query().Get("account"); only != "" {
		var kept []report.Account
		for _, acc := range d.Accounts {
			if acc.ID == only {
				kept = append(kept, acc)
			}
		}
		if kept == nil {
			return problem(http.StatusNotFound, codeNotFound, "no such account")
		}
		d.Accounts = kept
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": p.From, "to": p.To, "items": report.NetWorth(d, p), "accounts": report.AccountValues(d, p)})
	return nil
}

func (a *api) reportInvestments(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	d, err := a.reportData(r, c, today)
	if err != nil {
		return err
	}
	only := r.URL.Query().Get("account")
	out := []report.AccountReturn{}
	found := false
	for _, acc := range d.Accounts {
		if acc.Kind != ledger.Investment || (only != "" && acc.ID != only) {
			continue
		}
		found = true
		out = append(out, report.Returns(d, acc.ID, today))
	}
	if only != "" && !found {
		return problem(http.StatusNotFound, codeNotFound, "no such investment account")
	}
	body := map[string]any{"today": today, "items": out}
	if only == "" {
		body["all"] = report.ReturnsAll(d, today)
	}
	writeJSON(w, http.StatusOK, body)
	return nil
}

// reportYear is the year in review (issue #235): ?year=, the current one
// by default, never a later one.
func (a *api) reportYear(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	year := today.Year()
	if v := r.URL.Query().Get("year"); v != "" {
		y, err := strconv.Atoi(v)
		if err != nil || y < 1900 || y > today.Year() {
			return invalid(field("year", "invalid"))
		}
		year = y
	}
	defs, due, err := a.store.LoadBudgets(r.Context(), c.UserID(), today)
	if err != nil {
		return err
	}
	// Up to the end of this year, as a budget's history: a budget's current
	// period counts the movements dated after today.
	d, err := a.reportData(r, c, civil.EndOfYear(today))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, report.Year(d, defs, due, year, today))
	return nil
}

// movementQuery is the filters the transaction list and the movements
// report read alike: account, category, merchant, event, the amount
// without sign and the origin.
type movementQuery struct {
	Account, Category, Merchant, Event, Origin string
	AmountMin, AmountMax                       *int64
}

// movementParams reads them, adding to fs an error for each bad value, in
// the order amount_min, amount_max, origin.
func movementParams(r *http.Request, fs *[]FieldError) movementQuery {
	q := r.URL.Query()
	m := movementQuery{Account: q.Get("account"), Category: q.Get("category"), Merchant: q.Get("merchant"), Event: q.Get("event"),
		Origin: q.Get("origin")}
	m.AmountMin = centsParam(r, "amount_min", fs)
	m.AmountMax = centsParam(r, "amount_max", fs)
	switch m.Origin {
	case "", store.OriginRecurring, store.OriginManual:
	default:
		*fs = append(*fs, field("origin", "invalid"))
	}
	return m
}

// maxReportYears bounds the years side by side, as maxReportDays does a
// report's days.
const maxReportYears = 50

// reportYears puts the years from–to side by side (issue #272): up to the
// current one by default, and from four years before to.
func (a *api) reportYears(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	var fs []FieldError
	year := func(name string) *int {
		v := r.URL.Query().Get(name)
		if v == "" {
			return nil
		}
		y, err := strconv.Atoi(v)
		if err != nil || y < 1900 || y > today.Year() {
			fs = append(fs, field(name, "invalid"))
			return nil
		}
		return &y
	}
	fromQ, toQ := year("from"), year("to")
	if len(fs) > 0 {
		return invalid(fs...)
	}
	to := today.Year()
	if toQ != nil {
		to = *toQ
	}
	from := max(to-4, 1900)
	if fromQ != nil {
		from = *fromQ
	}
	if to < from {
		return invalid(field("to", "before_from"))
	}
	if to-from >= maxReportYears {
		return invalid(field("to", "range_too_long"))
	}
	d, err := a.reportData(r, c, today)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, report.Years(d, from, to, today))
	return nil
}
