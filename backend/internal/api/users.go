package api

import (
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/auth"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// The administrator's routes: they manage accounts and never return anyone's
// data.

func (a *api) listUsers(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	us, err := a.store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": us})
	return nil
}

type newUserBody struct {
	registerBody
	Role *string `json:"role"`
}

func validRole(s string) bool { return s == store.RoleAdmin || s == store.RoleUser }

func (a *api) createUser(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var b newUserBody
	if err := decode(r, &b); err != nil {
		return err
	}
	role := store.RoleUser
	if b.Role != nil {
		if !validRole(*b.Role) {
			return invalid(field("role", "invalid"))
		}
		role = *b.Role
	}
	in, err := b.check()
	if err != nil {
		return err
	}
	in.Role = role
	u, err := a.store.CreateUser(r.Context(), in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, u)
	return nil
}

type userPatchBody struct {
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
	Role        *string `json:"role"`
	Disabled    *bool   `json:"disabled"`
	Password    *string `json:"password"`
}

func (a *api) patchUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b userPatchBody
	if err := decode(r, &b); err != nil {
		return err
	}
	id := r.PathValue("id")
	b.DisplayName, b.Email = trimPtr(b.DisplayName), trimPtr(b.Email)
	fs := checkProfile(b.DisplayName, b.Email)
	if b.Role != nil && !validRole(*b.Role) {
		fs = append(fs, field("role", "invalid"))
	}
	if b.Password != nil {
		fs = append(fs, checkPassword("password", *b.Password)...)
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	if id == c.UserID() && b.Disabled != nil && *b.Disabled {
		return problem(http.StatusConflict, "cannot_disable_self", "an administrator cannot disable themselves")
	}
	p := store.UserPatch{DisplayName: b.DisplayName, Email: b.Email, Role: b.Role, Disabled: b.Disabled}
	if b.Password != nil {
		hash, err := auth.HashPassword(*b.Password)
		if err != nil {
			return err
		}
		p.PasswordHash = &hash
	}
	u, err := a.store.UpdateUser(r.Context(), id, p)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, u)
	return nil
}

func (a *api) deleteUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteUser(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) getRegistration(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	reg, err := a.store.Registration(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]bool{"open": reg == store.RegistrationOpen})
	return nil
}

type registrationBody struct {
	Open *bool `json:"open"`
}

func (a *api) patchRegistration(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var b registrationBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if b.Open == nil {
		return invalid(field("open", "required"))
	}
	if err := a.store.SetRegistrationOpen(r.Context(), *b.Open); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]bool{"open": *b.Open})
	return nil
}

// Tokens.

type tokenBody struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type createdToken struct {
	store.Token
	Plain string `json:"token"`
}

func (a *api) listTokens(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ts, err := a.store.ListTokens(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ts})
	return nil
}

func (a *api) createToken(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b tokenBody
	if err := decode(r, &b); err != nil {
		return err
	}
	b.Name = strings.TrimSpace(b.Name)
	var fs []FieldError
	if b.Name == "" || len([]rune(b.Name)) > 60 {
		fs = append(fs, field("name", "invalid"))
	}
	if b.Scope != store.ScopeRead && b.Scope != store.ScopeReadWrite {
		fs = append(fs, field("scope", "invalid"))
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	plain, hash, hint := auth.NewAPIToken()
	t, err := a.store.CreateToken(r.Context(), c.UserID(), b.Name, b.Scope, hash, hint)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, createdToken{Token: t, Plain: plain})
	return nil
}

func (a *api) deleteToken(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteToken(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
