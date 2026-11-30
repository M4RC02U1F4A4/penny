package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// optionalID is a JSON field that can be absent, null, or an id: PATCH
// needs to tell "leave alone" from "clear".
type optionalID struct {
	Set   bool
	Value *string
}

func (o *optionalID) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

type categoryBody struct {
	Name      *string    `json:"name"`
	Color     *string    `json:"color"`
	Icon      *string    `json:"icon"`
	ParentID  optionalID `json:"parent_id"`
	SortOrder *int       `json:"sort_order"`
}

func (b categoryBody) apply(in store.CategoryInput) (store.CategoryInput, error) {
	if b.Name != nil {
		in.Name = strings.TrimSpace(*b.Name)
	}
	if b.Color != nil {
		in.Color = *b.Color
	}
	if b.Icon != nil {
		in.Icon = *b.Icon
	}
	if b.ParentID.Set {
		in.ParentID = b.ParentID.Value
	}
	if b.SortOrder != nil {
		in.SortOrder = *b.SortOrder
	}
	fs := append(checkName(in.Name), checkLook(in.Color, in.Icon)...)
	if len(fs) > 0 {
		return in, invalid(fs...)
	}
	return in, nil
}

func (a *api) listCategories(w http.ResponseWriter, r *http.Request, c *Caller) error {
	cs, err := a.store.ListCategories(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": cs})
	return nil
}

func (a *api) createCategory(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b categoryBody
	if err := decode(r, &b); err != nil {
		return err
	}
	in, err := b.apply(store.CategoryInput{Color: "#64748b", Icon: "tag"})
	if err != nil {
		return err
	}
	cat, err := a.store.CreateCategory(r.Context(), c.UserID(), in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, cat)
	return nil
}

func (a *api) patchCategory(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b categoryBody
	if err := decode(r, &b); err != nil {
		return err
	}
	id := r.PathValue("id")
	cur, err := a.store.GetCategory(r.Context(), c.UserID(), id)
	if err != nil {
		return err
	}
	in, err := b.apply(store.CategoryInput{Name: cur.Name, Color: cur.Color, Icon: cur.Icon, ParentID: cur.ParentID, SortOrder: cur.SortOrder})
	if err != nil {
		return err
	}
	cat, err := a.store.UpdateCategory(r.Context(), c.UserID(), id, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, cat)
	return nil
}

type deleteCategoryBody struct {
	MoveTo optionalID `json:"move_to"`
}

func (a *api) deleteCategory(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b deleteCategoryBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if !b.MoveTo.Set {
		return invalid(field("move_to", "required"))
	}
	if err := a.store.DeleteCategory(r.Context(), c.UserID(), r.PathValue("id"), b.MoveTo.Value); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Merchants.

type merchantBody struct {
	Name string `json:"name"`
}

func (b *merchantBody) check() error {
	b.Name = strings.TrimSpace(b.Name)
	if fs := checkName(b.Name); len(fs) > 0 {
		return invalid(fs...)
	}
	return nil
}

func (a *api) listMerchants(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ms, err := a.store.ListMerchants(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ms})
	return nil
}

func (a *api) createMerchant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b merchantBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if err := b.check(); err != nil {
		return err
	}
	m, err := a.store.CreateMerchant(r.Context(), c.UserID(), b.Name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, m)
	return nil
}

func (a *api) patchMerchant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b merchantBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if err := b.check(); err != nil {
		return err
	}
	m, err := a.store.RenameMerchant(r.Context(), c.UserID(), r.PathValue("id"), b.Name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, m)
	return nil
}

type mergeBody struct {
	Into string `json:"into"`
}

func (a *api) mergeMerchant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b mergeBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if b.Into == "" {
		return invalid(field("into", "required"))
	}
	m, err := a.store.MergeMerchant(r.Context(), c.UserID(), r.PathValue("id"), b.Into)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, m)
	return nil
}
