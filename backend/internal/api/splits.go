package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// splitBody is a split in a request (issue #140). On create account_id,
// date and parts are required; on patch parts replace the old ones.
type splitBody struct {
	AccountID   *string            `json:"account_id"`
	Date        *civil.Date        `json:"date"`
	Description *string            `json:"description"`
	MerchantID  optional[string]   `json:"merchant_id"`
	Merchant    *string            `json:"merchant"`
	Note        *string            `json:"note"`
	EventID     optional[string]   `json:"event_id"`
	ExternalID  optional[string]   `json:"external_id"`
	Parts       *[]store.SplitPart `json:"parts"`
	// Replaces, on create only, is the movement the split takes the place of.
	Replaces *string `json:"replaces"`
}

// merchantName reads a merchant given by name: trimmed (nil when absent),
// exclusive_with_merchant_id when a merchant_id is given too, invalid when
// it is not a valid name.
func merchantName(merchant *string, idSet bool) (*string, []FieldError) {
	if merchant == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*merchant)
	switch {
	case idSet:
		return &name, []FieldError{field("merchant", "exclusive_with_merchant_id")}
	case !limits.ValidName(name):
		return &name, []FieldError{field("merchant", "invalid")}
	}
	return &name, nil
}

func (b splitBody) apply(in store.SplitInput) (store.SplitInput, error) {
	var fs []FieldError
	if b.AccountID != nil {
		in.AccountID = *b.AccountID
	}
	if b.Date != nil {
		in.Date = *b.Date
	}
	if b.Description != nil {
		in.Description = strings.TrimSpace(*b.Description)
	}
	if b.MerchantID.Set {
		in.MerchantID, in.MerchantName = b.MerchantID.Value, nil
	}
	if b.Merchant != nil {
		name, mfs := merchantName(b.Merchant, b.MerchantID.Set)
		fs = append(fs, mfs...)
		in.MerchantID, in.MerchantName = nil, name
	}
	if b.Note != nil {
		in.Note = *b.Note
	}
	if b.EventID.Set {
		in.EventID = b.EventID.Value
	}
	if b.ExternalID.Set {
		in.ExternalID = b.ExternalID.Value
		fs = append(fs, checkExternalID(in.ExternalID)...)
	}
	if b.Parts != nil {
		in.Parts = append([]store.SplitPart{}, *b.Parts...)
	}
	if in.AccountID == "" {
		fs = append(fs, field("account_id", "required"))
	}
	if in.Date == 0 {
		fs = append(fs, field("date", "required"))
	}
	if len(in.Parts) < 2 || len(in.Parts) > store.MaxSplitParts {
		fs = append(fs, field("parts", "count"))
	}
	for i, p := range in.Parts {
		if p.Amount >= 0 || !ledger.ValidAmount(p.Amount) {
			fs = append(fs, field(fmt.Sprintf("parts[%d].amount", i), "invalid"))
		}
	}
	fs = append(fs, checkText("description", in.Description, limits.DescriptionLength)...)
	fs = append(fs, checkText("note", in.Note, limits.NoteLength)...)
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) createSplit(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b splitBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.SplitInput{})
	if err != nil {
		return err
	}
	if b.Replaces != nil {
		in.Replaces = *b.Replaces
	}
	sp, err := a.store.CreateSplit(r.Context(), c.UserID(), in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, sp)
	return nil
}

func (a *api) getSplit(w http.ResponseWriter, r *http.Request, c *Caller) error {
	sp, err := a.store.GetSplit(r.Context(), c.UserID(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, sp)
	return nil
}

func (a *api) patchSplit(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b splitBody
	if err := decode(r, &b); err != nil {
		return err
	}
	sp, err := a.store.UpdateSplit(r.Context(), c.UserID(), r.PathValue("id"), func(cur store.Split) (store.SplitInput, error) {
		if b.Replaces != nil {
			return store.SplitInput{}, invalid(field("replaces", "not_allowed"))
		}
		return b.apply(store.SplitInput{AccountID: cur.AccountID, Date: cur.Date, Description: cur.Description, MerchantID: cur.MerchantID,
			Note: cur.Note, EventID: cur.EventID, ExternalID: cur.ExternalID, Parts: cur.Parts})
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, sp)
	return nil
}

func (a *api) deleteSplit(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteSplit(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
