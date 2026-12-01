package api

import (
	"crypto/rand"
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
	// time_zone lets clients count days as the server does (PENNY_TIMEZONE).
	writeJSON(w, http.StatusOK, map[string]any{"registration": reg, "time_zone": a.cfg.Location.String()})
	return nil
}

type registerBody struct {
	Username    string  `json:"username"`
	Password    string  `json:"password"`
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
}

func (b *registerBody) check() (store.NewUser, error) {
	b.Username = strings.TrimSpace(b.Username)
	b.DisplayName, b.Email = trimPtr(b.DisplayName), trimPtr(b.Email)
	fs := append(checkUsername(b.Username), checkPassword("password", b.Password)...)
	fs = append(fs, checkProfile(b.DisplayName, b.Email)...)
	if len(fs) > 0 {
		return store.NewUser{}, invalid(fs...)
	}
	hash, err := auth.HashPassword(b.Password)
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
		return problem(http.StatusConflict, "registration_closed", "registration is closed")
	}
	in, err := b.check()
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
		auth.DummyVerify(b.Password)
		return errBadLogin
	}
	if err != nil {
		return err
	}
	userKey := u.ID + "|" + addr
	if ok, after := reserve(a.loginUserAny, u.ID, a.loginUser, userKey); !ok {
		return rateLimited(after)
	}
	ok, err := auth.VerifyPassword(u.PasswordHash, b.Password)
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
func (a *api) checkOwnPassword(c *Caller, pw, fieldName string) error {
	if ok, after := a.loginUser.Allow(c.UserID()); !ok {
		return rateLimited(after)
	}
	ok, err := auth.VerifyPassword(c.User.PasswordHash, pw)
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
	if err := a.checkOwnPassword(c, b.Password, "password"); err != nil {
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
	if err := a.checkOwnPassword(c, b.CurrentPassword, "current_password"); err != nil {
		return err
	}
	hash, err := auth.HashPassword(b.NewPassword)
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

// resetCodeAlphabet leaves out the characters easy to confuse (0/O, 1/I/L):
// 12 of them carry about 59 bits.
const resetCodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

const resetCodeValidity = 24 * time.Hour

// newResetCode returns a code like K7QM-4TPX-9RHC.
func newResetCode() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 0, 14)
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			out = append(out, '-')
		}
		// 256 = 8·31 + 8: drop the bias by redrawing would cost a loop for
		// a negligible gain at 59 bits; modulo is fine here.
		out = append(out, resetCodeAlphabet[int(v)%len(resetCodeAlphabet)])
	}
	return string(out), nil
}

// resetCodeHash normalises what a person types (case, dashes, spaces)
// before hashing.
func resetCodeHash(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(code) {
		if r != '-' && r != ' ' {
			b.WriteRune(r)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// createResetCode gives an administrator a one-time code for a user to
// choose a new password: the administrator never knows the password
// (issue #101). A new code replaces the previous one.
func (a *api) createResetCode(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	code, err := newResetCode()
	if err != nil {
		return err
	}
	expires := a.now().Add(resetCodeValidity)
	if err := a.store.SetResetCode(r.Context(), r.PathValue("id"), resetCodeHash(code), expires); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_at": expires.UTC().Format(time.RFC3339)})
	return nil
}

type resetBody struct {
	Username    string `json:"username"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

var errBadResetCode = problem(http.StatusUnauthorized, "reset_code_invalid", "the code is not right or has expired")

// resetPassword spends a one-time code: the new password is set, every
// session and API token of the user ends, and this browser is signed in.
// Wrong codes count like wrong passwords.
func (a *api) resetPassword(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if ok, after := a.loginIP.Allow(a.clientAddress(r)); !ok {
		return rateLimited(after)
	}
	var b resetBody
	if err := decode(r, &b); err != nil {
		return err
	}
	if fs := checkPassword("new_password", b.NewPassword); len(fs) > 0 {
		return invalid(fs...)
	}
	sum := sha256.Sum256([]byte("reset|" + strings.ToLower(strings.TrimSpace(b.Username))))
	name := hex.EncodeToString(sum[:])
	addr := a.clientAddress(r)
	if ok, after := reserve(a.loginUnknownAny, name, a.loginUnknown, name+"|"+addr); !ok {
		return rateLimited(after)
	}
	hash, err := auth.HashPassword(b.NewPassword)
	if err != nil {
		return err
	}
	u, err := a.store.UseResetCode(r.Context(), b.Username, resetCodeHash(b.Code), hash)
	if errors.Is(err, store.ErrResetCodeInvalid) {
		return errBadResetCode
	}
	if err != nil {
		return err
	}
	a.loginUnknown.Release(name + "|" + addr)
	a.loginUnknownAny.Release(name)
	if err := a.startSession(w, r, u); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, u)
	return nil
}
