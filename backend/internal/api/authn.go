package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/auth"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// The session cookie's names. With secure cookies the __Host- prefix makes
// the browser refuse one that is not Secure, has a Domain or another Path:
// a sibling host of the same parent domain cannot plant its own (issue
// #210). On plain http the browser would refuse the prefix, so the cookie
// keeps the plain name there.
const (
	sessionCookieSecure = "__Host-penny_session"
	sessionCookiePlain  = "penny_session"
)

// sessionCookie is the session cookie's name in this configuration; the
// other name is never read.
func (a *api) sessionCookie() string {
	if a.cfg.SecureCookies {
		return sessionCookieSecure
	}
	return sessionCookiePlain
}

// Caller is who is calling. UserID is the only owner a data query ever
// filters on: it never comes from the request.
type Caller struct {
	User        store.User
	ViaToken    bool
	Scope       string
	SessionHash string
}

func (c *Caller) UserID() string { return c.User.ID }

// authenticate resolves the credentials of a request against the route's
// access. Public routes get a nil caller unless a valid session is there.
func (a *api) authenticate(w http.ResponseWriter, r *http.Request, access Access) (*Caller, error) {
	c, err := a.caller(r)
	if err != nil {
		return nil, err
	}
	if access == Public {
		return c, nil
	}
	if c == nil {
		return nil, problem(http.StatusUnauthorized, codeUnauthorized, "sign in or send a token")
	}
	switch access {
	case Session, Admin:
		if c.ViaToken {
			return nil, problem(http.StatusForbidden, codeSessionRequired, "this needs a browser session, not a token")
		}
		if access == Admin && c.User.Role != store.RoleAdmin {
			return nil, problem(http.StatusForbidden, codeForbidden, "administrators only")
		}
	case Data:
		if c.ViaToken && c.Scope == store.ScopeRead && !safeMethod(r.Method) {
			return nil, problem(http.StatusForbidden, codeTokenReadOnly, "this token can only read")
		}
	}
	return c, nil
}

// caller reads a bearer token or the session cookie. A bad bearer token is
// a 401; a stale cookie is just no session.
func (a *api) caller(r *http.Request) (*Caller, error) {
	if h := r.Header.Get("Authorization"); h != "" {
		plain, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || !strings.HasPrefix(plain, auth.TokenPrefix) {
			return nil, problem(http.StatusUnauthorized, codeUnauthorized, "the Authorization header must be Bearer pny_…")
		}
		u, t, err := a.store.TokenUser(r.Context(), auth.HashToken(plain))
		if errors.Is(err, store.ErrNotFound) {
			return nil, problem(http.StatusUnauthorized, codeUnauthorized, "unknown or revoked token")
		}
		if err != nil {
			return nil, err
		}
		setLogUser(r, u.ID)
		return &Caller{User: u, ViaToken: true, Scope: t.Scope}, nil
	}
	ck, err := r.Cookie(a.sessionCookie())
	if err != nil || ck.Value == "" {
		return nil, nil
	}
	hash := auth.HashToken(ck.Value)
	u, err := a.store.SessionUser(r.Context(), hash)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	setLogUser(r, u.ID)
	return &Caller{User: u, SessionHash: hash}, nil
}

// startSession makes a session for u and sets its cookie.
func (a *api) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	plain, hash := auth.NewSessionToken()
	if err := a.store.CreateSession(r.Context(), u.ID, hash, a.cfg.SessionTTL); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     a.sessionCookie(),
		Value:    plain,
		Path:     "/",
		Expires:  a.now().Add(a.cfg.SessionTTL),
		MaxAge:   int(a.cfg.SessionTTL / time.Second),
		HttpOnly: true,
		Secure:   a.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode,
	})
	return nil
}

func (a *api) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: a.sessionCookie(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.cfg.SecureCookies, SameSite: http.SameSiteStrictMode,
	})
}
