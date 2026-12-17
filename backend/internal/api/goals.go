package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// goalBody is a goal in a request (issue #237). On create name, target and
// kind are required, with account_ids for kind accounts or account_id for
// a pot; kind and a pot's account never change.
type goalBody struct {
	Name       *string              `json:"name"`
	Target     *int64               `json:"target"`
	Due        optional[civil.Date] `json:"due"`
	Icon       *string              `json:"icon"`
	Color      *string              `json:"color"`
	Kind       *string              `json:"kind"`
	AccountIDs *[]string            `json:"account_ids"`
	Since      optional[civil.Date] `json:"since"`
	AccountID  *string              `json:"account_id"`
	Archived   *bool                `json:"archived"`
}

func (b goalBody) apply(in store.GoalInput, create bool) (store.GoalInput, error) {
	var fs []FieldError
	if create {
		if b.Target == nil {
			fs = append(fs, field("target", "required"))
		}
		switch {
		case b.Kind == nil:
			fs = append(fs, field("kind", "required"))
		case *b.Kind == report.GoalAccounts || *b.Kind == report.GoalPot:
			in.Kind = *b.Kind
		default:
			fs = append(fs, field("kind", "invalid"))
		}
	} else {
		if b.Kind != nil && *b.Kind != in.Kind {
			fs = append(fs, field("kind", "read_only"))
		}
		if b.AccountID != nil && (in.AccountID == nil || *b.AccountID != *in.AccountID) {
			fs = append(fs, field("account_id", "read_only"))
		}
	}
	if b.Name != nil {
		in.Name = strings.TrimSpace(*b.Name)
	}
	if b.Target != nil {
		in.Target = *b.Target
	}
	if b.Due.Set {
		in.Due = b.Due.Value
		if in.Due != nil {
			// A goal is reached by a month: its last day.
			end := civil.EndOfMonth(*in.Due)
			in.Due = &end
		}
	}
	if b.Icon != nil {
		in.Icon = *b.Icon
	}
	if b.Color != nil {
		in.Color = *b.Color
	}
	if b.Archived != nil {
		in.Archived = *b.Archived
	}
	if b.Since.Set {
		in.Since = b.Since.Value
	}
	if b.AccountIDs != nil {
		in.AccountIDs = nil
		for _, id := range *b.AccountIDs {
			if !slices.Contains(in.AccountIDs, id) {
				in.AccountIDs = append(in.AccountIDs, id)
			}
		}
	}
	if create && b.AccountID != nil {
		in.AccountID = b.AccountID
	}
	fs = append(fs, checkName(in.Name)...)
	fs = append(fs, checkLook(in.Color, in.Icon)...)
	if in.Target <= 0 || !ledger.ValidAmount(in.Target) {
		fs = append(fs, field("target", "out_of_range"))
	}
	switch in.Kind {
	case report.GoalAccounts:
		if len(in.AccountIDs) == 0 {
			fs = append(fs, field("account_ids", "required"))
		} else if len(in.AccountIDs) > limits.Accounts {
			fs = append(fs, field("account_ids", "too_many"))
		}
		if in.AccountID != nil {
			fs = append(fs, field("account_id", "not_allowed"))
		}
	case report.GoalPot:
		if in.AccountID == nil {
			fs = append(fs, field("account_id", "required"))
		}
		if len(in.AccountIDs) > 0 {
			fs = append(fs, field("account_ids", "not_allowed"))
		}
		if in.Since != nil {
			fs = append(fs, field("since", "not_allowed"))
		}
	}
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

// goalView is a goal with how it is doing today.
type goalView struct {
	store.Goal
	report.GoalFigures
}

// goalViews returns every goal of the user with its figures.
func (a *api) goalViews(r *http.Request, c *Caller) ([]goalView, error) {
	gs, defs, err := a.store.LoadGoals(r.Context(), c.UserID())
	if err != nil {
		return nil, err
	}
	today := a.today()
	d, err := a.reportData(r, c, today)
	if err != nil {
		return nil, err
	}
	figs := report.Goals(d, defs, today)
	out := make([]goalView, len(gs))
	for i := range gs {
		out[i] = goalView{gs[i], figs[i]}
	}
	return out, nil
}

func (a *api) goalView(r *http.Request, c *Caller, id string) (goalView, error) {
	vs, err := a.goalViews(r, c)
	if err != nil {
		return goalView{}, err
	}
	for _, v := range vs {
		if v.ID == id {
			return v, nil
		}
	}
	return goalView{}, store.ErrNotFound
}

// listGoals: ?archived=true includes the archived ones, ?account= keeps
// the pots of that account.
func (a *api) listGoals(w http.ResponseWriter, r *http.Request, c *Caller) error {
	vs, err := a.goalViews(r, c)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	archived, account := q.Get("archived") == "true", q.Get("account")
	out := []goalView{}
	for _, v := range vs {
		if (v.Archived && !archived) || (account != "" && (v.AccountID == nil || *v.AccountID != account)) {
			continue
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (a *api) getGoal(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := a.goalView(r, c, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (a *api) createGoal(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b goalBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.GoalInput{Icon: "piggy-bank", Color: "#4da568"}, true)
	if err != nil {
		return err
	}
	g, err := a.store.CreateGoal(r.Context(), c.UserID(), in, a.today())
	if err != nil {
		return err
	}
	v, err := a.goalView(r, c, g.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (a *api) patchGoal(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b goalBody
	if err := decode(r, &b); err != nil {
		return err
	}
	g, err := a.store.UpdateGoal(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Goal) (store.GoalInput, error) {
		return b.apply(store.GoalInput{Name: cur.Name, Target: cur.Target, Due: cur.Due, Icon: cur.Icon, Color: cur.Color, Kind: cur.Kind,
			AccountIDs: cur.AccountIDs, Since: cur.Since, AccountID: cur.AccountID, Archived: cur.Archived}, false)
	}, a.today())
	if err != nil {
		return err
	}
	v, err := a.goalView(r, c, g.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (a *api) deleteGoal(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteGoal(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) listGoalMoves(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ms, err := a.store.ListGoalMoves(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ms})
	return nil
}

// createGoalMove puts money in a pot (a positive amount) or takes it out
// (a negative one), today by default.
func (a *api) createGoalMove(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b struct {
		Date   *civil.Date `json:"date"`
		Amount *int64      `json:"amount"`
	}
	if err := decode(r, &b); err != nil {
		return err
	}
	switch {
	case b.Amount == nil:
		return invalid(field("amount", "required"))
	case *b.Amount == 0 || !ledger.ValidAmount(*b.Amount):
		return invalid(field("amount", "out_of_range"))
	}
	date := a.today()
	if b.Date != nil {
		date = *b.Date
	}
	m, err := a.store.AddGoalMove(r.Context(), c.UserID(), r.PathValue("id"), date, *b.Amount)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, m)
	return nil
}

func (a *api) deleteGoalMove(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteGoalMove(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
