package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

const (
	maxBatch     = 1000
	defaultLimit = 50
	maxLimit     = 200
)

func checkText(name, v string, max int) []FieldError {
	if limits.TooLong(v, max) {
		return []FieldError{field(name, "too_long")}
	}
	return nil
}

// transactionBody is a new transaction or a PATCH of one.
type transactionBody struct {
	AccountID   optional[string]     `json:"account_id"`
	Date        *civil.Date          `json:"date"`
	Amount      *int64               `json:"amount"`
	Description *string              `json:"description"`
	CategoryID  optional[string]     `json:"category_id"`
	MerchantID  optional[string]     `json:"merchant_id"`
	Merchant    *string              `json:"merchant"`
	Note        *string              `json:"note"`
	NeedsReview *bool                `json:"needs_review"`
	Draft       *bool                `json:"draft"`
	ExternalID  optional[string]     `json:"external_id"`
	CapitalFlow *bool                `json:"capital_flow"`
	FeeCost     optional[string]     `json:"fee_cost_account_id"`
	CashbackBP  optional[int]        `json:"cashback_bp"`
	CashbackTo  optional[string]     `json:"cashback_account_id"`
	CashbackOn  optional[civil.Date] `json:"cashback_date"`
	EventID     optional[string]     `json:"event_id"`
	// Owed replaces the open shares others owe back of the expense.
	Owed *[]store.OwedInput `json:"owed"`
}

func (b *transactionBody) check(create bool) []FieldError {
	var fs []FieldError
	if create {
		// Only a draft can be without an account (issue #166).
		if b.AccountID.Value == nil && (b.Draft == nil || !*b.Draft) {
			fs = append(fs, field("account_id", "required"))
		}
		if b.Date == nil {
			fs = append(fs, field("date", "required"))
		}
		if b.Amount == nil {
			fs = append(fs, field("amount", "required"))
		}
	}
	if b.Amount != nil {
		if *b.Amount == 0 {
			fs = append(fs, field("amount", "zero"))
		}
		fs = append(fs, checkAmount("amount", *b.Amount)...)
	}
	if b.Description != nil {
		t := strings.TrimSpace(*b.Description)
		b.Description = &t
		fs = append(fs, checkText("description", t, limits.DescriptionLength)...)
	}
	if b.Note != nil {
		fs = append(fs, checkText("note", *b.Note, limits.NoteLength)...)
	}
	var mfs []FieldError
	b.Merchant, mfs = merchantName(b.Merchant, b.MerchantID.Set)
	fs = append(fs, mfs...)
	if v := b.CashbackBP.Value; v != nil && (*v < 1 || *v > store.MaxCashbackBP) {
		fs = append(fs, field("cashback_bp", "invalid"))
	}
	if b.Owed != nil {
		fs = append(fs, checkOwed(*b.Owed)...)
	}
	return append(fs, checkExternalID(b.ExternalID.Value)...)
}

// checkExternalID: an external id is absent, or valid.
func checkExternalID(id *string) []FieldError {
	if id != nil && !limits.ValidExternalID(*id) {
		return []FieldError{field("external_id", "invalid")}
	}
	return nil
}

func (b *transactionBody) input() store.TransactionInput {
	in := store.TransactionInput{
		Date: *b.Date, Amount: *b.Amount, Draft: b.Draft != nil && *b.Draft,
		CategoryID: b.CategoryID.Value, MerchantID: b.MerchantID.Value, MerchantName: b.Merchant,
		NeedsReview: b.NeedsReview, ExternalID: b.ExternalID.Value,
		CapitalFlow: b.CapitalFlow != nil && *b.CapitalFlow, FeeCostAccountID: b.FeeCost.Value,
		CashbackBP: b.CashbackBP.Value, CashbackAccountID: b.CashbackTo.Value, CashbackDate: b.CashbackOn.Value, EventID: b.EventID.Value,
	}
	if b.Owed != nil {
		in.Owed = *b.Owed
	}
	if b.AccountID.Value != nil {
		in.AccountID = *b.AccountID.Value
	}
	if b.Description != nil {
		in.Description = *b.Description
	}
	if b.Note != nil {
		in.Note = *b.Note
	}
	return in
}

func (a *api) createTransaction(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b transactionBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if fs := b.check(true); len(fs) > 0 {
		return invalid(fs...)
	}
	t, err := a.store.CreateTransaction(r.Context(), c.UserID(), b.input())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, t)
	return nil
}

type batchBody struct {
	Items batchItems `json:"items"`
}

// batchItems decodes the items one by one and stops at the first past
// maxBatch, before building the rest (issue #209).
type batchItems []transactionBody

func (items *batchItems) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		// null, or not an array: the standard decoding says which.
		return json.Unmarshal(data, (*[]transactionBody)(items))
	}
	*items = (*items)[:0]
	for dec.More() {
		if len(*items) == maxBatch {
			return invalid(field("items", "count"))
		}
		var b transactionBody
		if err := dec.Decode(&b); err != nil {
			return err
		}
		*items = append(*items, b)
	}
	_, err := dec.Token()
	return err
}

func (a *api) createTransactionBatch(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b batchBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if len(b.Items) == 0 || len(b.Items) > maxBatch {
		return invalid(field("items", "count"))
	}
	var fs []FieldError
	ins := make([]store.TransactionInput, len(b.Items))
	for i := range b.Items {
		line := i
		lineErrs := b.Items[i].check(true)
		for _, f := range lineErrs {
			f.Line = &line
			fs = append(fs, f)
		}
		if len(lineErrs) == 0 {
			ins[i] = b.Items[i].input()
		}
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	res, err := a.store.CreateTransactions(r.Context(), c.UserID(), ins)
	var be *store.BatchError
	if errors.As(err, &be) {
		f, ok := storeFieldError(be.Err)
		if !ok {
			return be.Err
		}
		line := be.Line
		f.Line = &line
		return invalid(f)
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": res})
	return nil
}

func (a *api) getTransaction(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := a.store.GetTransaction(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (a *api) patchTransaction(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b transactionBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if fs := b.check(false); len(fs) > 0 {
		return invalid(fs...)
	}
	t, err := a.store.UpdateTransaction(r.Context(), c.UserID(), r.PathValue("id"), store.TransactionPatch{
		AccountSet: b.AccountID.Set, AccountID: b.AccountID.Value, Date: b.Date, Amount: b.Amount, Description: b.Description,
		CategorySet: b.CategoryID.Set, CategoryID: b.CategoryID.Value,
		MerchantSet: b.MerchantID.Set, MerchantID: b.MerchantID.Value, MerchantName: b.Merchant,
		Note: b.Note, NeedsReview: b.NeedsReview, Draft: b.Draft, ExternalSet: b.ExternalID.Set, ExternalID: b.ExternalID.Value,
		CapitalFlow: b.CapitalFlow, FeeCostSet: b.FeeCost.Set, FeeCostID: b.FeeCost.Value,
		CashbackSet: b.CashbackBP.Set, CashbackBP: b.CashbackBP.Value, CashbackAccountSet: b.CashbackTo.Set, CashbackAccountID: b.CashbackTo.Value,
		CashbackDateSet: b.CashbackOn.Set, CashbackDate: b.CashbackOn.Value,
		EventSet: b.EventID.Set, EventID: b.EventID.Value, OwedSet: b.Owed != nil, Owed: sliceOf(b.Owed),
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (a *api) deleteTransaction(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteTransaction(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// centsParam reads an amount in cents, zero or more; nil when absent.
func centsParam(r *http.Request, name string, fs *[]FieldError) *int64 {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		*fs = append(*fs, field(name, "invalid"))
		return nil
	}
	return &n
}

// pageParams reads limit and cursor.
func pageParams(r *http.Request) (int, string, []FieldError) {
	q := r.URL.Query()
	limit := defaultLimit
	var fs []FieldError
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			fs = append(fs, field("limit", "invalid"))
		} else {
			limit = n
		}
	}
	return limit, q.Get("cursor"), fs
}

func dateParam(r *http.Request, name string, fs *[]FieldError) *civil.Date {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil
	}
	d, err := civil.Parse(v)
	if err != nil {
		*fs = append(*fs, field(name, "invalid"))
		return nil
	}
	return &d
}

func (a *api) listTransactions(w http.ResponseWriter, r *http.Request, c *Caller) error {
	q := r.URL.Query()
	limit, cursor, fs := pageParams(r)
	m := movementParams(r, &fs)
	f := store.TransactionFilter{
		AccountID: m.Account, CategoryID: m.Category, MerchantID: m.Merchant,
		Kind: q.Get("kind"), Q: strings.TrimSpace(q.Get("q")), EventID: m.Event,
		AmountMin: m.AmountMin, AmountMax: m.AmountMax, Origin: m.Origin, Only: q.Get("only"),
	}
	switch f.Only {
	case "", store.OnlyCashback, store.OnlyRefunds:
	default:
		fs = append(fs, field("only", "invalid"))
	}
	f.From = dateParam(r, "from", &fs)
	f.To = dateParam(r, "to", &fs)
	for _, flag := range []struct {
		name string
		dst  **bool
	}{{"needs_review", &f.NeedsReview}, {"cashback", &f.Cashback}, {"draft", &f.Draft}} {
		switch q.Get(flag.name) {
		case "":
		case "true", "false":
			v := q.Get(flag.name) == "true"
			*flag.dst = &v
		default:
			fs = append(fs, field(flag.name, "invalid"))
		}
	}
	switch f.Kind {
	case "", store.KindExpense, store.KindIncome, store.KindTransfer:
	default:
		fs = append(fs, field("kind", "invalid"))
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	page, err := a.store.ListTransactions(r.Context(), c.UserID(), f, limit, cursor)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// Transfers.

type transferBody struct {
	FromAccountID    *string          `json:"from_account_id"`
	ToAccountID      *string          `json:"to_account_id"`
	Date             *civil.Date      `json:"date"`
	Amount           *int64           `json:"amount"`
	Fee              *int64           `json:"fee"`
	FeeAccountID     optional[string] `json:"fee_account_id"`
	FeeCostAccountID optional[string] `json:"fee_cost_account_id"`
	FeeCategoryID    optional[string] `json:"fee_category_id"`
	Note             *string          `json:"note"`
	ExternalID       optional[string] `json:"external_id"`
}

// sameSide moves an account chosen on one side of a transfer (who pays its
// fee, whose cost it is) to that side's new account when the accounts
// change: the old from account becomes the new from account, the old to
// account the new to account. Anything else is dropped, so the default
// applies.
func sameSide(id *string, oldFrom string, oldTo *string, newFrom string, newTo *string) *string {
	switch {
	case id == nil:
		return nil
	case *id == oldFrom:
		return &newFrom
	case oldTo != nil && *id == *oldTo && newTo != nil:
		return newTo
	}
	return nil
}

// apply lays the body over in and checks the result.
func (b transferBody) apply(in store.TransferInput) (store.TransferInput, error) {
	if b.FromAccountID != nil {
		in.FromAccountID = *b.FromAccountID
	}
	if b.ToAccountID != nil {
		in.ToAccountID = *b.ToAccountID
	}
	if b.Date != nil {
		in.Date = *b.Date
	}
	if b.Amount != nil {
		in.Amount = *b.Amount
	}
	if b.Fee != nil {
		in.Fee = *b.Fee
	}
	if b.FeeAccountID.Set {
		in.FeeAccountID = b.FeeAccountID.Value
	}
	if b.FeeCostAccountID.Set {
		in.FeeCostAccountID = b.FeeCostAccountID.Value
	}
	if b.FeeCategoryID.Set {
		in.FeeCategoryID = b.FeeCategoryID.Value
		in.FeeCategoryCarried = false
	}
	if b.Note != nil {
		in.Note = *b.Note
	}
	if b.ExternalID.Set {
		in.ExternalID = b.ExternalID.Value
	}
	var fs []FieldError
	if in.FromAccountID == "" {
		fs = append(fs, field("from_account_id", "required"))
	}
	if in.ToAccountID == "" {
		fs = append(fs, field("to_account_id", "required"))
	}
	if in.Amount <= 0 {
		fs = append(fs, field("amount", "not_positive"))
	}
	fs = append(fs, checkAmount("amount", in.Amount)...)
	if in.Fee < 0 {
		fs = append(fs, field("fee", "negative"))
	}
	fs = append(fs, checkAmount("fee", in.Fee)...)
	fs = append(fs, checkText("note", in.Note, limits.NoteLength)...)
	fs = append(fs, checkExternalID(in.ExternalID)...)
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) createTransfer(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b transferBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if b.Date == nil {
		return invalid(field("date", "required"))
	}
	in, err := b.apply(store.TransferInput{})
	if err != nil {
		return err
	}
	t, err := a.store.CreateTransfer(r.Context(), c.UserID(), in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, t)
	return nil
}

func (a *api) getTransfer(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := a.store.GetTransfer(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (a *api) patchTransfer(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b transferBody
	if err := decode(r, &b); err != nil {
		return err
	}
	t, err := a.store.UpdateTransfer(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Transfer) (store.TransferInput, error) {
		in, err := b.apply(store.TransferInput{
			FromAccountID: cur.FromAccountID, ToAccountID: cur.ToAccountID, Date: cur.Date, Amount: cur.Amount, Fee: cur.Fee,
			FeeAccountID: cur.FeeAccountID, FeeCostAccountID: cur.FeeCostAccountID, Note: cur.Note, ExternalID: cur.ExternalID,
			FeeCategoryID: cur.FeeCategoryID, FeeCategoryCarried: true,
		})
		if err != nil {
			return in, err
		}
		// Whose cost the fee is follows from the accounts: a stored choice
		// is kept only between two investments, and only if the body leaves
		// it. Who pays it stays on the same side of the transfer (issue #26).
		if b.FromAccountID != nil || b.ToAccountID != nil {
			if !b.FeeCostAccountID.Set {
				in.FeeCostAccountID = nil
			}
			if !b.FeeAccountID.Set {
				in.FeeAccountID = sameSide(cur.FeeAccountID, cur.FromAccountID, &cur.ToAccountID, in.FromAccountID, &in.ToAccountID)
			}
		}
		return in, nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (a *api) deleteTransfer(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteTransfer(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) listTransfers(w http.ResponseWriter, r *http.Request, c *Caller) error {
	limit, cursor, fs := pageParams(r)
	from := dateParam(r, "from", &fs)
	to := dateParam(r, "to", &fs)
	if len(fs) > 0 {
		return invalid(fs...)
	}
	page, err := a.store.ListTransfers(r.Context(), c.UserID(), r.URL.Query().Get("account"), from, to, limit, cursor)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}
