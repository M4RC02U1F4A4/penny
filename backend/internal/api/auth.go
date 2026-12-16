package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/M4RC02U1F4A4/penny/backend/internal/auth"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ratelimit"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)

const (
	minPassword    = 10
	maxPassword    = 256
	maxDisplayName = 60
	maxEmail       = 254
)

func checkUsername(s string) []FieldError {
	if !usernamePattern.MatchString(s) {
		return []FieldError{field("username", "invalid")}
	}
	return nil
}

func checkPassword(name, pw string) []FieldError {
	n := utf8.RuneCountInString(pw)
	if n < minPassword {
		return []FieldError{field(name, "too_short")}
	}
	if n > maxPassword {
		return []FieldError{field(name, "too_long")}
	}
	return nil
}

func checkProfile(displayName, email *string) []FieldError {
	var fs []FieldError
	if displayName != nil && utf8.RuneCountInString(*displayName) > maxDisplayName {
		fs = append(fs, field("display_name", "too_long"))
	}
	if email != nil && *email != "" && (len(*email) > maxEmail || !strings.Contains(*email, "@")) {
		fs = append(fs, field("email", "invalid"))
	}
	return fs
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	return &t
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a *api) authConfig(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	reg, err := a.store.Registration(r.Context())
	if err != nil {
		return err
	}
	// time_zone lets clients count days as the server does (PENNY_TIMEZONE);
	// version is the running server's, as /healthz says (issue #232).
	writeJSON(w, http.StatusOK, map[string]any{"registration": reg, "time_zone": a.cfg.Location.String(), "version": a.version})
	return nil
}

type registerBody struct {
	Username    string  `json:"username"`
	Password    string  `json:"password"`
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
}

func (b *registerBody) check(ctx context.Context) (store.NewUser, error) {
	b.Username = strings.TrimSpace(b.Username)
	b.DisplayName, b.Email = trimPtr(b.DisplayName), trimPtr(b.Email)
	fs := append(checkUsername(b.Username), checkPassword("password", b.Password)...)
	fs = append(fs, checkProfile(b.DisplayName, b.Email)...)
	if len(fs) > 0 {
		return store.NewUser{}, invalid(fs...)
	}
	hash, err := auth.HashPassword(ctx, b.Password)
	if err != nil {
		return store.NewUser{}, err
	}
	return store.NewUser{Username: b.Username, DisplayName: deref(b.DisplayName), Email: deref(b.Email), PasswordHash: hash}, nil
}

func (a *api) register(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if ok, after := a.loginIP.Allow(a.clientAddress(r)); !ok {
		return rateLimited(after)
	}
	var b registerBody
	if err := decode(r, &b); err != nil {
		return err
	}
	// Closed is answered before the password is hashed (64 MiB of work);
	// the store checks again in its transaction.
	reg, err := a.store.Registration(r.Context())
	if err != nil {
		return err
	}
	if reg == store.RegistrationClosed {
		return problem(http.StatusConflict, store.CodeRegistrationClosed, "registration is closed")
	}
	in, err := b.check(r.Context())
	if err != nil {
		return err
	}
	u, err := a.store.Register(r.Context(), in)
	if err != nil {
		return err
	}
	if err := a.startSession(w, r, u); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, u)
	return nil
}

type loginBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

var errBadLogin = problem(http.StatusUnauthorized, codeUnauthorized, "wrong username or password")

func (a *api) login(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if ok, after := a.loginIP.Allow(a.clientAddress(r)); !ok {
		return rateLimited(after)
	}
	var b loginBody
	if err := decode(r, &b); err != nil {
		return err
	}
	// Failures count per user and client address (issue #23: a stranger
	// cannot lock a user out), with a looser cap per user against guessing
	// from many addresses. The cap is checked first, so once it is reached
	// no new per-address key is made: the keys stay bounded by the users.
	// Unknown names go through two limiters of their own with the same
	// counts, keyed by the name's hash so a long name costs nothing to
	// remember: both cases answer the same way at the same moment, and the
	// limit says nothing about which names exist. A slot is reserved
	// before the password is checked and given back on success: parallel
	// attempts cannot exceed the limit.
	addr := a.clientAddress(r)
	u, err := a.store.UserByUsername(r.Context(), b.Username)
	if errors.Is(err, store.ErrNotFound) {
		sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(b.Username))))
		name := hex.EncodeToString(sum[:])
		if ok, after := reserve(a.loginUnknownAny, name, a.loginUnknown, name+"|"+addr); !ok {
			return rateLimited(after)
		}
		auth.DummyVerify(r.Context(), b.Password)
		return errBadLogin
	}
	if err != nil {
		return err
	}
	userKey := u.ID + "|" + addr
	if ok, after := reserve(a.loginUserAny, u.ID, a.loginUser, userKey); !ok {
		return rateLimited(after)
	}
	ok, err := auth.VerifyPassword(r.Context(), u.PasswordHash, b.Password)
	if err != nil {
		return err
	}
	if !ok || u.Disabled {
		return errBadLogin
	}
	a.loginUser.Release(userKey)
	a.loginUserAny.Release(u.ID)
	if err := a.store.TouchLogin(r.Context(), u.ID); err != nil {
		return err
	}
	if err := a.startSession(w, r, u); err != nil {
		return err
	}
	u, err = a.store.UserByID(r.Context(), u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, u)
	return nil
}

// reserve takes a slot in the overall limiter, then in the per-address one,
// giving the first back when the second refuses.
func reserve(all *ratelimit.Limiter, allKey string, one *ratelimit.Limiter, oneKey string) (bool, time.Duration) {
	if ok, after := all.Allow(allKey); !ok {
		return false, after
	}
	if ok, after := one.Allow(oneKey); !ok {
		all.Release(allKey)
		return false, after
	}
	return true, 0
}

func (a *api) logout(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c != nil && c.SessionHash != "" {
		if err := a.store.DeleteSession(r.Context(), c.SessionHash); err != nil {
			return err
		}
	}
	a.clearSessionCookie(w)
	// The browser drops what it cached for the site, the picture included,
	// for whoever uses it next (issue #210).
	w.Header().Set("Clear-Site-Data", `"cache"`)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) getMe(w http.ResponseWriter, r *http.Request, c *Caller) error {
	writeJSON(w, http.StatusOK, c.User)
	return nil
}

type mePatch struct {
	DisplayName *string          `json:"display_name"`
	Email       *string          `json:"email"`
	Language    optional[string] `json:"language"`
	// Notifications turns kinds of push notification on or off (issue #156).
	Notifications *struct {
		Due  *bool `json:"due"`
		Over *bool `json:"over"`
		Pace *bool `json:"pace"`
	} `json:"notifications"`
}

// languages are the interface languages a user can choose (issue #154).
var languages = map[string]bool{"it": true, "en": true, "fr": true, "es": true, "de": true}

func (a *api) patchMe(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b mePatch
	if err := decode(r, &b); err != nil {
		return err
	}
	b.DisplayName, b.Email = trimPtr(b.DisplayName), trimPtr(b.Email)
	fs := checkProfile(b.DisplayName, b.Email)
	if b.Language.Set && b.Language.Value != nil && !languages[*b.Language.Value] {
		fs = append(fs, field("language", "invalid"))
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	p := store.UserPatch{DisplayName: b.DisplayName, Email: b.Email, SetLanguage: b.Language.Set, Language: b.Language.Value}
	if n := b.Notifications; n != nil {
		p.Due, p.Over, p.Pace = n.Due, n.Over, n.Pace
	}
	u, err := a.store.UpdateUser(r.Context(), c.UserID(), p)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, u)
	return nil
}

// checkOwnPassword checks the caller's password before a change of
// password or the deletion of the account. Failures count in the same
// per-user limiter as the login's: a slot is reserved before the check and
// given back on success.
func (a *api) checkOwnPassword(ctx context.Context, c *Caller, pw, fieldName string) error {
	if ok, after := a.loginUser.Allow(c.UserID()); !ok {
		return rateLimited(after)
	}
	ok, err := auth.VerifyPassword(ctx, c.User.PasswordHash, pw)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusUnprocessableEntity, codeWrongPassword, "the password is not right", field(fieldName, codeWrongPassword))
	}
	a.loginUser.Release(c.UserID())
	return nil
}

type passwordBody struct {
	Password string `json:"password"`
}

func (a *api) deleteMe(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b passwordBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if err := a.checkOwnPassword(r.Context(), c, b.Password, "password"); err != nil {
		return err
	}
	if err := a.store.DeleteUser(r.Context(), c.UserID()); err != nil {
		return err
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type changePasswordBody struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	// RevokeTokens also deletes every API token of the user (issue #101).
	RevokeTokens bool `json:"revoke_tokens"`
}

// changePassword ends every session of the user, this one included, and
// starts a fresh one for this browser.
func (a *api) changePassword(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b changePasswordBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if fs := checkPassword("new_password", b.NewPassword); len(fs) > 0 {
		return invalid(fs...)
	}
	if err := a.checkOwnPassword(r.Context(), c, b.CurrentPassword, "current_password"); err != nil {
		return err
	}
	hash, err := auth.HashPassword(r.Context(), b.NewPassword)
	if err != nil {
		return err
	}
	u, err := a.store.UpdateUser(r.Context(), c.UserID(), store.UserPatch{PasswordHash: &hash})
	if err != nil {
		return err
	}
	if b.RevokeTokens {
		if err := a.store.RevokeTokens(r.Context(), c.UserID()); err != nil {
			return err
		}
	}
	if err := a.startSession(w, r, u); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
