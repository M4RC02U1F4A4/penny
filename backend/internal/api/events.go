package api

import (
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// maxEventIDs bounds one POST /events/{id}/transactions.
const maxEventIDs = 1000

// eventBody is an event in a request (issue #136). On create name and
// amount are required.
type eventBody struct {
	Name     *string              `json:"name"`
	Amount   *int64               `json:"amount"`
	Start    optional[civil.Date] `json:"start"`
	End      optional[civil.Date] `json:"end"`
	Icon     *string              `json:"icon"`
	Color    *string              `json:"color"`
	Archived *bool                `json:"archived"`
}

func (b eventBody) apply(in store.EventInput, create bool) (store.EventInput, error) {
	var fs []FieldError
	if create && b.Amount == nil {
		fs = append(fs, field("amount", "required"))
	}
	if b.Name != nil {
		in.Name = strings.TrimSpace(*b.Name)
	}
	if b.Amount != nil {
		in.Amount = *b.Amount
	}
	if b.Start.Set {
		in.Start = b.Start.Value
	}
	if b.End.Set {
		in.End = b.End.Value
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
	fs = append(fs, checkName(in.Name)...)
	fs = append(fs, checkLook(in.Color, in.Icon)...)
	if in.Amount < 0 || !ledger.ValidAmount(in.Amount) {
		fs = append(fs, field("amount", "out_of_range"))
	}
	if in.Start != nil && in.End != nil && *in.End < *in.Start {
		fs = append(fs, field("end", "before_start"))
	}
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) listEvents(w http.ResponseWriter, r *http.Request, c *Caller) error {
	es, err := a.store.ListEvents(r.Context(), c.UserID(), r.URL.Query().Get("archived") == "true", a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": es})
	return nil
}

func (a *api) getEvent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	e, err := a.store.GetEvent(r.Context(), c.UserID(), r.PathValue("id"), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

func (a *api) createEvent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b eventBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.EventInput{Icon: "plane", Color: "#1570ef"}, true)
	if err != nil {
		return err
	}
	e, err := a.store.CreateEvent(r.Context(), c.UserID(), in, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, e)
	return nil
}

func (a *api) patchEvent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b eventBody
	if err := decode(r, &b); err != nil {
		return err
	}
	e, err := a.store.UpdateEvent(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Event) (store.EventInput, error) {
		return b.apply(store.EventInput{Name: cur.Name, Amount: cur.Amount, Start: cur.Start, End: cur.End, Icon: cur.Icon, Color: cur.Color,
			Archived: cur.Archived}, false)
	}, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

func (a *api) deleteEvent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteEvent(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// addToEvent puts several transactions in an event at once.
func (a *api) addToEvent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b struct {
		IDs []string `json:"ids"`
	}
	if err := decode(r, &b); err != nil {
		return err
	}
	if len(b.IDs) == 0 || len(b.IDs) > maxEventIDs {
		return invalid(field("ids", "count"))
	}
	if err := a.store.AddToEvent(r.Context(), c.UserID(), r.PathValue("id"), b.IDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
