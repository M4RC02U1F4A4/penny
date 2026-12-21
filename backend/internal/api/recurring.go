package api

import (
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/schedule"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// seriesBody is a new series or a PATCH of one.
type seriesBody struct {
	Kind             *string              `json:"kind"`
	AccountID        *string              `json:"account_id"`
	ToAccountID      optional[string]     `json:"to_account_id"`
	Amount           *int64               `json:"amount"`
	Fee              *int64               `json:"fee"`
	FeeAccountID     optional[string]     `json:"fee_account_id"`
	FeeCostAccountID optional[string]     `json:"fee_cost_account_id"`
	Description      *string              `json:"description"`
	CategoryID       optional[string]     `json:"category_id"`
	MerchantID       optional[string]     `json:"merchant_id"`
	Merchant         *string              `json:"merchant"`
	Note             *string              `json:"note"`
	EveryN           *int                 `json:"every_n"`
	Unit             *string              `json:"unit"`
	AnchorDate       *civil.Date          `json:"anchor_date"`
	StartDate        *civil.Date          `json:"start_date"`
	EndDate          optional[civil.Date] `json:"end_date"`
	WeekendShift     *string              `json:"weekend_shift"`
	Active           *bool                `json:"active"`
	AutoPost         *bool                `json:"auto_post"`
}

func seriesInput(s store.Series) store.SeriesInput {
	return store.SeriesInput{
		Kind: s.Kind, AccountID: s.AccountID, ToAccountID: s.ToAccountID, Amount: s.Amount, Fee: s.Fee,
		FeeAccountID: s.FeeAccountID, FeeCostAccountID: s.FeeCostAccountID, Description: s.Description,
		CategoryID: s.CategoryID, MerchantID: s.MerchantID, Note: s.Note, EveryN: s.EveryN, Unit: s.Unit,
		AnchorDate: s.AnchorDate, StartDate: s.StartDate, EndDate: s.EndDate, WeekendShift: s.WeekendShift,
		Active: s.Active, AutoPost: s.AutoPost,
	}
}

// apply lays the body over in and checks the result.
func (b seriesBody) apply(in store.SeriesInput, create bool) (store.SeriesInput, error) {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&in.Kind, b.Kind)
	set(&in.AccountID, b.AccountID)
	set(&in.Unit, b.Unit)
	set(&in.WeekendShift, b.WeekendShift)
	set(&in.Note, b.Note)
	if b.Description != nil {
		in.Description = strings.TrimSpace(*b.Description)
	}
	if b.ToAccountID.Set {
		in.ToAccountID = b.ToAccountID.Value
	}
	if b.FeeAccountID.Set {
		in.FeeAccountID = b.FeeAccountID.Value
	}
	if b.FeeCostAccountID.Set {
		in.FeeCostAccountID = b.FeeCostAccountID.Value
	}
	if b.CategoryID.Set {
		in.CategoryID = b.CategoryID.Value
	}
	if b.MerchantID.Set {
		in.MerchantID = b.MerchantID.Value
	}
	var merchantErrs []FieldError
	if b.Merchant != nil {
		in.MerchantName, merchantErrs = merchantName(b.Merchant, b.MerchantID.Set)
		in.MerchantID = nil
	}
	if b.Amount != nil {
		in.Amount = *b.Amount
	}
	if b.Fee != nil {
		in.Fee = *b.Fee
	}
	if b.EveryN != nil {
		in.EveryN = *b.EveryN
	}
	if b.StartDate != nil {
		in.StartDate = *b.StartDate
		if create && b.AnchorDate == nil {
			in.AnchorDate = *b.StartDate
		}
	}
	if b.AnchorDate != nil {
		in.AnchorDate = *b.AnchorDate
	}
	if b.EndDate.Set {
		in.EndDate = b.EndDate.Value
	}
	if b.Active != nil {
		in.Active = *b.Active
	}
	if b.AutoPost != nil {
		in.AutoPost = *b.AutoPost
	}

	var fs []FieldError
	if create && b.StartDate == nil {
		fs = append(fs, field("start_date", "required"))
	}
	if in.AccountID == "" {
		fs = append(fs, field("account_id", "required"))
	}
	switch in.Kind {
	case store.SeriesTransaction:
		if in.Amount == 0 {
			fs = append(fs, field("amount", "zero"))
		}
		in.ToAccountID, in.Fee, in.FeeAccountID, in.FeeCostAccountID = nil, 0, nil, nil
	case store.SeriesTransfer:
		if in.Amount <= 0 {
			fs = append(fs, field("amount", "not_positive"))
		}
		if in.ToAccountID == nil {
			fs = append(fs, field("to_account_id", "required"))
		}
		if in.Fee < 0 {
			fs = append(fs, field("fee", "negative"))
		}
		in.CategoryID, in.MerchantID, in.MerchantName = nil, nil, nil
	default:
		fs = append(fs, field("kind", "invalid"))
	}
	fs = append(fs, checkAmount("amount", in.Amount)...)
	fs = append(fs, checkAmount("fee", in.Fee)...)
	fs = append(fs, checkText("description", in.Description, limits.DescriptionLength)...)
	fs = append(fs, checkText("note", in.Note, limits.NoteLength)...)
	if in.EveryN < 1 || in.EveryN > limits.MaxEveryN {
		fs = append(fs, field("every_n", "invalid"))
	}
	if !schedule.ValidUnit(in.Unit) {
		fs = append(fs, field("unit", "invalid"))
	}
	// Daily series cannot move off the weekend: Saturday, Sunday and Monday
	// would post on the same day (issue #231).
	if !schedule.ValidWeekendShift(in.WeekendShift) {
		fs = append(fs, field("weekend_shift", "invalid"))
	} else if in.Unit == schedule.Day && in.WeekendShift != schedule.ShiftNone {
		fs = append(fs, field("weekend_shift", "not_with_day_unit"))
	}
	if in.EndDate != nil && *in.EndDate < in.StartDate {
		fs = append(fs, field("end_date", "before_start"))
	}
	// Both merchant and merchant_id are refused whatever the kind; a bad
	// name only when the series keeps it (a transfer drops it).
	if in.MerchantName != nil || b.MerchantID.Set {
		fs = append(fs, merchantErrs...)
	}
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) listSeries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ss, err := a.store.ListSeries(r.Context(), c.UserID(), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ss})
	return nil
}

func (a *api) createSeries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b seriesBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.SeriesInput{EveryN: 1, Unit: schedule.Month, WeekendShift: schedule.ShiftNone, Active: true, AutoPost: true}, true)
	if err != nil {
		return err
	}
	s, err := a.store.CreateSeries(r.Context(), c.UserID(), in, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, s)
	return nil
}

func (a *api) getSeries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	s, err := a.store.GetSeries(r.Context(), c.UserID(), r.PathValue("id"), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s)
	return nil
}

func (a *api) patchSeries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b seriesBody
	if err := decode(r, &b); err != nil {
		return err
	}
	s, err := a.store.UpdateSeries(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Series) (store.SeriesInput, error) {
		in, err := b.apply(seriesInput(cur), false)
		if err != nil {
			return in, err
		}
		// As for a transfer (issue #26): when the accounts change and the
		// body leaves them, the fee's payer stays on the same side and whose
		// cost it is follows from the new accounts.
		if b.AccountID != nil || b.ToAccountID.Set {
			if !b.FeeAccountID.Set {
				in.FeeAccountID = sameSide(cur.FeeAccountID, cur.AccountID, cur.ToAccountID, in.AccountID, in.ToAccountID)
			}
			if !b.FeeCostAccountID.Set {
				in.FeeCostAccountID = nil
			}
		}
		return in, nil
	}, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s)
	return nil
}

func (a *api) deleteSeries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteSeries(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// maxOccurrenceDays bounds the range of a series' occurrences (about ten
// years).
const maxOccurrenceDays = 3660

func (a *api) listOccurrences(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	// Not ordered: this route has never refused a to before from.
	p, err := dateRange(r, report.Period{From: today.AddMonths(-12, 1), To: today.AddMonths(3, 31)}, maxOccurrenceDays, false)
	if err != nil {
		return err
	}
	os, err := a.store.ListOccurrences(r.Context(), c.UserID(), r.PathValue("id"), p.From, p.To, today)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": os})
	return nil
}

type overrideBody struct {
	DueDate *civil.Date `json:"due_date"`
	Date    *civil.Date `json:"date"`
	Amount  *int64      `json:"amount"`
	Fee     *int64      `json:"fee"`
}

func (b overrideBody) check() error {
	var fs []FieldError
	if b.Amount != nil {
		if *b.Amount == 0 {
			fs = append(fs, field("amount", "zero"))
		}
		fs = append(fs, checkAmount("amount", *b.Amount)...)
	}
	if b.Fee != nil && (*b.Fee < 0 || !validFee(*b.Fee)) {
		fs = append(fs, field("fee", "invalid"))
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	return nil
}

func validFee(f int64) bool { return len(checkAmount("fee", f)) == 0 }

func (b overrideBody) override() store.Override {
	return store.Override{Date: b.Date, Amount: b.Amount, Fee: b.Fee}
}

func (a *api) postOccurrence(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b overrideBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if b.DueDate == nil {
		return invalid(field("due_date", "required"))
	}
	if err := b.check(); err != nil {
		return err
	}
	o, err := a.store.PostByHand(r.Context(), c.UserID(), r.PathValue("id"), *b.DueDate, b.override(), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, o)
	return nil
}

func (a *api) confirmOccurrence(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b overrideBody
	if r.ContentLength != 0 {
		if err := decode(r, &b); err != nil {
			return err
		}
	}
	if b.DueDate != nil {
		return invalid(field("due_date", "not_allowed"))
	}
	if err := b.check(); err != nil {
		return err
	}
	o, err := a.store.ConfirmOccurrence(r.Context(), c.UserID(), r.PathValue("id"), b.override())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, o)
	return nil
}

func (a *api) skipOccurrence(w http.ResponseWriter, r *http.Request, c *Caller) error {
	o, err := a.store.SkipOccurrence(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, o)
	return nil
}

// seriesCost is what one active series takes over the next 12 months.
type seriesCost struct {
	SeriesID    string `json:"series_id"`
	Occurrences int    `json:"occurrences"`
	Total       int64  `json:"total"`
	// Fees is what a transfer's fee takes over the year, negative (issue #152).
	Fees int64 `json:"fees"`
}

// recurringCosts is what each active series takes (or brings) from today
// over the next 12 months: its amount times its due dates (issue #139).
func (a *api) recurringCosts(w http.ResponseWriter, r *http.Request, c *Caller) error {
	today := a.today()
	to := yearAfter(today)
	srs, err := a.store.ListSeries(r.Context(), c.UserID(), today)
	if err != nil {
		return err
	}
	items := []seriesCost{}
	for _, s := range srs {
		if !s.Running() {
			continue
		}
		n := len(schedule.DueDates(s.Schedule(), today, to))
		if n == 0 {
			continue
		}
		c := seriesCost{SeriesID: s.ID, Occurrences: n, Total: int64(n) * s.Amount}
		if s.Kind == store.SeriesTransfer {
			c.Fees = -int64(n) * s.Fee
		}
		items = append(items, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": today, "to": to, "items": items})
	return nil
}

// yearAfter is the last day of the year that starts on from: the day before
// the same date a year later, where 29 February a year later is 1 March
// (issue #149).
func yearAfter(from civil.Date) civil.Date {
	y, m, d := from.YMD()
	return civil.New(y+1, m, d).AddDays(-1)
}
