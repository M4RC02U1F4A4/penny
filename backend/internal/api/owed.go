package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// checkOwed checks the shares others owe back of an expense (issue #200),
// trimming the names: each a name and an amount above zero.
func checkOwed(sh []store.OwedInput) []FieldError {
	if len(sh) > limits.OwedShares {
		return []FieldError{field("owed", "too_many")}
	}
	var fs []FieldError
	for i := range sh {
		sh[i].Person = strings.TrimSpace(sh[i].Person)
		if !limits.ValidName(sh[i].Person) {
			fs = append(fs, field(fmt.Sprintf("owed[%d].person", i), "invalid"))
		}
		if sh[i].Amount <= 0 {
			fs = append(fs, field(fmt.Sprintf("owed[%d].amount", i), "invalid"))
		} else {
			fs = append(fs, checkAmount(fmt.Sprintf("owed[%d].amount", i), sh[i].Amount)...)
		}
	}
	return fs
}

func sliceOf[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

func (a *api) listOwed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	l, err := a.store.ListOwed(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

// receiveBody: the shares that came back, where and when; amount, with one
// share only, is what came back of it.
type receiveBody struct {
	IDs       []string    `json:"ids"`
	AccountID *string     `json:"account_id"`
	Date      *civil.Date `json:"date"`
	Amount    *int64      `json:"amount"`
}

func (a *api) receiveOwed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b receiveBody
	if err := decode(r, &b); err != nil {
		return err
	}
	var fs []FieldError
	if len(b.IDs) == 0 || len(b.IDs) > limits.OwedShares {
		fs = append(fs, field("ids", "count"))
	}
	if b.AccountID == nil {
		fs = append(fs, field("account_id", "required"))
	}
	if b.Date == nil {
		fs = append(fs, field("date", "required"))
	}
	if b.Amount != nil {
		switch {
		case len(b.IDs) != 1:
			fs = append(fs, field("amount", "one_share_only"))
		case *b.Amount <= 0:
			fs = append(fs, field("amount", "invalid"))
		}
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	ts, err := a.store.ReceiveOwed(r.Context(), c.UserID(), b.IDs, *b.AccountID, *b.Date, b.Amount)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ts})
	return nil
}

func (a *api) linkOwed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b struct {
		TransactionID string `json:"transaction_id"`
	}
	if err := decode(r, &b); err != nil {
		return err
	}
	if b.TransactionID == "" {
		return invalid(field("transaction_id", "required"))
	}
	t, err := a.store.LinkOwed(r.Context(), c.UserID(), r.PathValue("id"), b.TransactionID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (a *api) forgiveOwed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	sh, err := a.store.ForgiveOwed(r.Context(), c.UserID(), r.PathValue("id"), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, sh)
	return nil
}
