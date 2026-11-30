package api

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

var (
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	iconPattern  = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

const maxName = 60

// validName is a name of an account, category, merchant or token: not
// empty, at most maxName characters.
func validName(name string) bool { return name != "" && utf8.RuneCountInString(name) <= maxName }

func checkName(name string) []FieldError {
	if !validName(name) {
		return []FieldError{field("name", "invalid")}
	}
	return nil
}

func checkLook(color, icon string) []FieldError {
	var fs []FieldError
	if !colorPattern.MatchString(color) {
		fs = append(fs, field("color", "invalid"))
	}
	if !iconPattern.MatchString(icon) {
		fs = append(fs, field("icon", "invalid"))
	}
	return fs
}

func checkAmount(name string, a int64) []FieldError {
	if !ledger.ValidAmount(a) {
		return []FieldError{field(name, "out_of_range")}
	}
	return nil
}

// accountBody is a new account, or a PATCH of one: absent fields keep their
// value.
type accountBody struct {
	Name           *string      `json:"name"`
	Kind           *ledger.Kind `json:"kind"`
	Subtype        *string      `json:"subtype"`
	Color          *string      `json:"color"`
	Icon           *string      `json:"icon"`
	OpeningDate    *civil.Date  `json:"opening_date"`
	OpeningBalance *int64       `json:"opening_balance"`
	Archived       *bool        `json:"archived"`
	SortOrder      *int         `json:"sort_order"`
}

// apply lays the body over in and checks the result.
func (b accountBody) apply(in store.AccountInput) (store.AccountInput, error) {
	if b.Name != nil {
		in.Name = strings.TrimSpace(*b.Name)
	}
	if b.Kind != nil {
		in.Kind = *b.Kind
	}
	if b.Subtype != nil {
		in.Subtype = *b.Subtype
	}
	if b.Color != nil {
		in.Color = *b.Color
	}
	if b.Icon != nil {
		in.Icon = *b.Icon
	}
	if b.OpeningDate != nil {
		in.OpeningDate = *b.OpeningDate
	}
	if b.OpeningBalance != nil {
		in.OpeningBalance = *b.OpeningBalance
	}
	if b.Archived != nil {
		in.Archived = *b.Archived
	}
	if b.SortOrder != nil {
		in.SortOrder = *b.SortOrder
	}
	fs := checkName(in.Name)
	if in.Kind != ledger.Cash && in.Kind != ledger.Investment {
		fs = append(fs, field("kind", "invalid"))
	} else if !ledger.ValidSubtype(in.Kind, in.Subtype) {
		fs = append(fs, field("subtype", "invalid"))
	}
	fs = append(fs, checkLook(in.Color, in.Icon)...)
	fs = append(fs, checkAmount("opening_balance", in.OpeningBalance)...)
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) listAccounts(w http.ResponseWriter, r *http.Request, c *Caller) error {
	archived := r.URL.Query().Get("archived") == "true"
	accs, err := a.store.ListAccounts(r.Context(), c.UserID(), archived, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": accs})
	return nil
}

func (a *api) getAccount(w http.ResponseWriter, r *http.Request, c *Caller) error {
	acc, err := a.store.GetAccount(r.Context(), c.UserID(), r.PathValue("id"), a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, acc)
	return nil
}

func (a *api) createAccount(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b accountBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.AccountInput{OpeningDate: a.today(), Color: "#2563eb", Icon: "wallet"})
	if err != nil {
		return err
	}
	acc, err := a.store.CreateAccount(r.Context(), c.UserID(), in, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, acc)
	return nil
}

func (a *api) patchAccount(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b accountBody
	if err := decode(r, &b); err != nil {
		return err
	}
	acc, err := a.store.UpdateAccount(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Account) (store.AccountInput, error) {
		return b.apply(store.AccountInput{
			Name: cur.Name, Kind: cur.Kind, Subtype: cur.Subtype, Color: cur.Color, Icon: cur.Icon,
			OpeningDate: cur.OpeningDate, OpeningBalance: cur.OpeningBalance, Archived: cur.Archived, SortOrder: cur.SortOrder,
		})
	}, a.today())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, acc)
	return nil
}

func (a *api) deleteAccount(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteAccount(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) listValuations(w http.ResponseWriter, r *http.Request, c *Caller) error {
	vs, err := a.store.ListValuations(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": vs})
	return nil
}

type valuationBody struct {
	Date  *civil.Date `json:"date"`
	Value *int64      `json:"value"`
}

func (b valuationBody) check(create bool) error {
	var fs []FieldError
	if create && b.Date == nil {
		fs = append(fs, field("date", "required"))
	}
	if create && b.Value == nil {
		fs = append(fs, field("value", "required"))
	}
	if b.Value != nil {
		fs = append(fs, checkAmount("value", *b.Value)...)
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	return nil
}

func (a *api) createValuation(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b valuationBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if err := b.check(true); err != nil {
		return err
	}
	v, err := a.store.CreateValuation(r.Context(), c.UserID(), r.PathValue("id"), *b.Date, *b.Value)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (a *api) patchValuation(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b valuationBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if err := b.check(false); err != nil {
		return err
	}
	v, err := a.store.UpdateValuation(r.Context(), c.UserID(), r.PathValue("id"), b.Date, b.Value)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (a *api) deleteValuation(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteValuation(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
