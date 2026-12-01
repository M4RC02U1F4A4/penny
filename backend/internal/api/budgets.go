package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// budgetBody is a budget in a request (issue #135). On create category,
// period, start, the end of a custom budget and amounts are required.
type budgetBody struct {
	CategoryID *string                `json:"category_id"`
	Period     *string                `json:"period"`
	Start      *civil.Date            `json:"start"`
	End        optional[civil.Date]   `json:"end"`
	Carry      *bool                  `json:"carry"`
	Amounts    *[]report.BudgetAmount `json:"amounts"`
	Archived   *bool                  `json:"archived"`
}

func (b budgetBody) apply(in store.BudgetInput) (store.BudgetInput, error) {
	if b.CategoryID != nil {
		in.CategoryID = *b.CategoryID
	}
	if b.Period != nil {
		in.Period = *b.Period
	}
	if b.Start != nil {
		in.Start = *b.Start
	}
	if b.End.Set {
		in.End = b.End.Value
	}
	if b.Carry != nil {
		in.Carry = *b.Carry
	}
	if b.Amounts != nil {
		in.Amounts = append([]report.BudgetAmount{}, *b.Amounts...)
	}
	if b.Archived != nil {
		in.Archived = *b.Archived
	}
	var fs []FieldError
	if in.CategoryID == "" {
		fs = append(fs, field("category_id", "required"))
	}
	switch in.Period {
	case report.BudgetMonth, report.BudgetQuarter, report.BudgetYear:
		if in.End != nil {
			fs = append(fs, field("end", "invalid"))
		}
	case report.BudgetCustom:
		if in.End == nil {
			fs = append(fs, field("end", "required"))
		} else if *in.End < in.Start {
			fs = append(fs, field("end", "before_from"))
		}
	default:
		fs = append(fs, field("period", "invalid"))
	}
	if in.Start == 0 {
		fs = append(fs, field("start", "required"))
	} else if y := in.Start.Year(); y < limits.BudgetFirstYear || y > limits.BudgetLastYear {
		fs = append(fs, field("start", "out_of_range"))
	}
	if in.Period == report.BudgetCustom && in.End != nil && civil.DaysBetween(in.Start, *in.End) >= limits.BudgetCustomDays {
		fs = append(fs, field("end", "range_too_long"))
	}
	if len(in.Amounts) == 0 {
		fs = append(fs, field("amounts", "required"))
	}
	for _, a := range in.Amounts {
		if a.Amount < 0 || !ledger.ValidAmount(a.Amount) {
			fs = append(fs, field("amounts", "invalid"))
			break
		}
	}
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) listBudgets(w http.ResponseWriter, r *http.Request, c *Caller) error {
	bs, err := a.store.ListBudgets(r.Context(), c.UserID(), r.URL.Query().Get("archived") == "true")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": bs})
	return nil
}

func (a *api) createBudget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b budgetBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.BudgetInput{})
	if err != nil {
		return err
	}
	out, err := a.store.CreateBudget(r.Context(), c.UserID(), in, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (a *api) patchBudget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b budgetBody
	if err := decode(r, &b); err != nil {
		return err
	}
	out, err := a.store.UpdateBudget(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Budget) (store.BudgetInput, error) {
		return b.apply(store.BudgetInput{CategoryID: cur.CategoryID, Period: cur.Period, Start: cur.Start, End: cur.End,
			Carry: cur.Carry, Amounts: cur.Amounts, Archived: cur.Archived})
	}, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) deleteBudget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteBudget(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// reportBudgets is every budget over the period containing a month
// (?month=YYYY-MM, the current one by default).
func (a *api) reportBudgets(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	month := civil.StartOfMonth(today)
	if v := r.URL.Query().Get("month"); v != "" {
		t, err := time.Parse("2006-01", v)
		if err != nil {
			return invalid(field("month", "invalid"))
		}
		month = civil.New(t.Year(), t.Month(), 1)
	}
	defs, due, err := a.store.LoadBudgets(r.Context(), c.UserID(), today)
	if err != nil {
		return err
	}
	// The data up to the latest end of a period containing the month.
	to := civil.EndOfMonth(month)
	for _, d := range defs {
		if p, ok := report.BudgetPeriod(d, month); ok {
			to = max(to, p.To)
		}
	}
	d, err := a.reportData(r, c, to)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"month": month, "items": report.Budgets(d, defs, due, month, today)})
	return nil
}

// reportBudgetSuggestion proposes the amount of a new budget (issue #138):
// ?category= and ?period= (month, quarter or year).
func (a *api) reportBudgetSuggestion(w http.ResponseWriter, r *http.Request, c *Caller) error {
	q := r.URL.Query()
	period := q.Get("period")
	if period != report.BudgetMonth && period != report.BudgetQuarter && period != report.BudgetYear {
		return invalid(field("period", "invalid"))
	}
	if _, err := a.store.GetCategory(r.Context(), c.UserID(), q.Get("category")); err != nil {
		return err
	}
	today := a.today()
	d, err := a.reportData(r, c, today)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestion": report.BudgetSuggestion(d, q.Get("category"), period, today)})
	return nil
}

// maxHistory bounds ?periods of a budget's history.
const maxHistory = 120

// budgetHistory is a budget's last periods, oldest first (?periods, 12 by
// default; issue #138).
func (a *api) budgetHistory(w http.ResponseWriter, r *http.Request, c *Caller) error {
	n := 12
	if v := r.URL.Query().Get("periods"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > maxHistory {
			return invalid(field("periods", "invalid"))
		}
		n = p
	}
	b, err := a.store.GetBudget(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	today := a.today()
	_, due, err := a.store.LoadBudgets(r.Context(), c.UserID(), today)
	if err != nil {
		return err
	}
	to := civil.EndOfYear(today)
	if b.End != nil && *b.End > to {
		to = *b.End
	}
	d, err := a.reportData(r, c, to)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": report.BudgetHistory(d, b.Def(), due, today, n)})
	return nil
}
