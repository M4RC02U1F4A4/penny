package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func registration(t *testing.T, c *client) string {
	var out struct{ Registration string }
	c.must(http.MethodGet, "/auth/config", nil, http.StatusOK, &out)
	return out.Registration
}

func TestFirstUserIsAdmin(t *testing.T) {
	ts := newTestServer(t)
	anon := ts.browser()
	if got := registration(t, anon); got != "first_user" {
		t.Fatalf("before: %s", got)
	}
	alice := ts.register("alice")
	if alice.user.Role != store.RoleAdmin {
		t.Fatalf("role %s", alice.user.Role)
	}
	if got := registration(t, anon); got != "closed" {
		t.Fatalf("after: %s", got)
	}
	var me store.User
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &me)
	if me.Username != "alice" {
		t.Fatalf("me %+v", me)
	}
}

func TestRegisterClosed(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	ts.browser().wantProblem(http.MethodPost, "/auth/register",
		map[string]any{"username": "bob", "password": testPassword}, http.StatusConflict, "registration_closed")
}

// Issue #81: closed registration answers before the body is checked and
// the password hashed.
func TestRegisterClosedBeforeHashing(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	ts.browser().wantProblem(http.MethodPost, "/auth/register",
		map[string]any{"username": "mallory", "password": "corta"}, http.StatusConflict, "registration_closed")
}

func TestRegisterOpen(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPatch, "/settings/registration", map[string]any{"open": true}, http.StatusOK, nil)
	var bob store.User
	ts.browser().must(http.MethodPost, "/auth/register", map[string]any{"username": "bob", "password": testPassword}, http.StatusCreated, &bob)
	if bob.Role != store.RoleUser {
		t.Fatalf("bob is %s", bob.Role)
	}
	ts.browser().wantProblem(http.MethodPost, "/auth/register",
		map[string]any{"username": "BOB", "password": testPassword}, http.StatusConflict, "username_taken")
}

func TestRegisterValidation(t *testing.T) {
	ts := newTestServer(t)
	p := ts.browser().wantProblem(http.MethodPost, "/auth/register",
		map[string]any{"username": "a", "password": "short"}, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 2 {
		t.Fatalf("errors %+v", p.Errors)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	c := ts.browser()
	wrong := c.do(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": "sbagliata!!"})
	unknown := c.do(http.MethodPost, "/auth/login", map[string]any{"username": "nessuno", "password": "sbagliata!!"})
	if wrong.status != http.StatusUnauthorized || string(wrong.body) != string(unknown.body) {
		t.Fatalf("wrong %d %s / unknown %d %s", wrong.status, wrong.body, unknown.status, unknown.body)
	}
	c.must(http.MethodPost, "/auth/login", map[string]any{"username": "ALICE", "password": testPassword}, http.StatusOK, nil)
	c.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
}

func TestLoginRateLimitPerUser(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	for i := range 5 {
		ts.clock.Advance(time.Second * 7) // stay under the per-address limit
		r := ts.browser().do(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": "sbagliata!!"})
		if r.status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, r.status)
		}
	}
	r := ts.browser().do(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": testPassword})
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("6th: %d %v", r.status, r.header)
	}
	ts.clock.Advance(16 * time.Minute)
	ts.browser().must(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": testPassword}, http.StatusOK, nil)
}

func TestLoginRateLimitPerAddress(t *testing.T) {
	ts := newTestServer(t)
	c := ts.browser()
	for range loginPerIP {
		c.do(http.MethodPost, "/auth/login", map[string]any{"username": "x", "password": "y"})
	}
	c.wantProblem(http.MethodPost, "/auth/login", map[string]any{"username": "x", "password": "y"}, http.StatusTooManyRequests, codeRateLimited)
}

func TestDisabledUserCannotLoginAndLosesSessions(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	alice.must(http.MethodPatch, "/users/"+bob.user.ID, map[string]any{"disabled": true}, http.StatusOK, nil)
	bob.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
	ts.browser().wantProblem(http.MethodPost, "/auth/login", map[string]any{"username": "bob", "password": testPassword}, http.StatusUnauthorized, codeUnauthorized)
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	other := ts.browser()
	other.must(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": testPassword}, http.StatusOK, nil)
	alice.wantProblem(http.MethodPost, "/me/password", map[string]any{"current_password": "sbagliata!!", "new_password": "nuova password lunga"},
		http.StatusUnprocessableEntity, codeWrongPassword)
	alice.must(http.MethodPost, "/me/password", map[string]any{"current_password": testPassword, "new_password": "nuova password lunga"}, http.StatusNoContent, nil)
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
	other.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
}

func TestLogout(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPost, "/auth/logout", nil, http.StatusNoContent, nil)
	alice.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
}

func TestSessionExpires(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	ts.clock.Advance(168*time.Hour + time.Second)
	alice.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
}

func TestLastAdmin(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	id := "/users/" + alice.user.ID
	alice.wantProblem(http.MethodPatch, id, map[string]any{"role": "user"}, http.StatusConflict, "last_admin")
	alice.wantProblem(http.MethodDelete, id, nil, http.StatusConflict, "last_admin")
	alice.wantProblem(http.MethodPatch, id, map[string]any{"disabled": true}, http.StatusConflict, "cannot_disable_self")
	alice.wantProblem(http.MethodDelete, "/me", map[string]any{"password": testPassword}, http.StatusConflict, "last_admin")
	alice.must(http.MethodPatch, "/users/"+bob.user.ID, map[string]any{"role": "admin"}, http.StatusOK, nil)
	alice.must(http.MethodPatch, id, map[string]any{"role": "user"}, http.StatusOK, nil)
}

func TestUserRoutesNeedAdmin(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	bob.wantProblem(http.MethodGet, "/users", nil, http.StatusForbidden, codeForbidden)
	bob.wantProblem(http.MethodPatch, "/users/"+alice.user.ID, map[string]any{"disabled": true}, http.StatusForbidden, codeForbidden)
	bob.wantProblem(http.MethodPatch, "/settings/registration", map[string]any{"open": true}, http.StatusForbidden, codeForbidden)
	adminToken := alice.tokenClient("read-write")
	adminToken.wantProblem(http.MethodGet, "/users", nil, http.StatusForbidden, codeSessionRequired)
}

func TestAdminCreatesAndResetsUsers(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	var carol store.User
	alice.must(http.MethodPost, "/users", map[string]any{"username": "carol", "password": testPassword}, http.StatusCreated, &carol)
	carolBrowser := ts.browser()
	carolBrowser.must(http.MethodPost, "/auth/login", map[string]any{"username": "carol", "password": testPassword}, http.StatusOK, nil)
	// The administrator cannot set a password (issue #101) …
	alice.wantProblem(http.MethodPatch, "/users/"+carol.ID, map[string]any{"password": "password temporanea"}, http.StatusBadRequest, codeInvalidRequest)
	// … but gives a one-time code, which carol spends to choose her own.
	var reset struct {
		Code      string `json:"code"`
		ExpiresAt string `json:"expires_at"`
	}
	alice.must(http.MethodPost, "/users/"+carol.ID+"/reset-code", nil, http.StatusCreated, &reset)
	if len(reset.Code) != 14 || reset.ExpiresAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("%+v", reset)
	}
	ts.browser().must(http.MethodPost, "/auth/reset", map[string]any{"username": "carol", "code": strings.ToLower(reset.Code), "new_password": "password nuova di carol"}, http.StatusOK, nil)
	carolBrowser.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
	ts.browser().must(http.MethodPost, "/auth/login", map[string]any{"username": "carol", "password": "password nuova di carol"}, http.StatusOK, nil)
	var list struct{ Items []map[string]any }
	alice.must(http.MethodGet, "/users", nil, http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Fatalf("users %d", len(list.Items))
	}
	for _, u := range list.Items {
		if _, ok := u["password_hash"]; ok {
			t.Fatal("hash in the list")
		}
		if len(u) != 10 {
			t.Fatalf("user carries more than the account: %v", u)
		}
	}
}

func TestAdminRoleValidation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	p := alice.wantProblem(http.MethodPost, "/users", map[string]any{"username": "carol", "password": testPassword, "role": "owner"},
		http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "role" || p.Errors[0].Code != "invalid" {
		t.Fatalf("%+v", p.Errors)
	}
	var carol store.User
	alice.must(http.MethodPost, "/users", map[string]any{"username": "carol", "password": testPassword, "role": "admin"}, http.StatusCreated, &carol)
	if carol.Role != store.RoleAdmin {
		t.Fatalf("carol is %s", carol.Role)
	}
	p = alice.wantProblem(http.MethodPatch, "/users/"+carol.ID, map[string]any{"role": "owner", "email": "carol"},
		http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 2 {
		t.Fatalf("%+v", p.Errors)
	}
	alice.wantProblem(http.MethodPatch, "/users/missing", map[string]any{"role": "user"}, http.StatusNotFound, codeNotFound)
}

// GET /settings/registration tells the administrator whether anyone may
// sign up; it is theirs only.
func TestRegistrationSetting(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	open := func() bool {
		t.Helper()
		var reg struct{ Open bool }
		alice.must(http.MethodGet, "/settings/registration", nil, http.StatusOK, &reg)
		return reg.Open
	}
	if open() {
		t.Fatal("open after the first user")
	}
	alice.must(http.MethodPatch, "/settings/registration", map[string]any{"open": true}, http.StatusOK, nil)
	if !open() {
		t.Fatal("still closed")
	}
	alice.wantProblem(http.MethodPatch, "/settings/registration", map[string]any{}, http.StatusUnprocessableEntity, codeValidationFailed)
	bob.wantProblem(http.MethodGet, "/settings/registration", nil, http.StatusForbidden, codeForbidden)
	alice.tokenClient("read").wantProblem(http.MethodGet, "/settings/registration", nil, http.StatusForbidden, codeSessionRequired)
}

func TestDeleteMeNeedsPassword(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	bob := ts.register("bob")
	bob.wantProblem(http.MethodDelete, "/me", map[string]any{"password": "sbagliata!!"}, http.StatusUnprocessableEntity, codeWrongPassword)
	bob.must(http.MethodDelete, "/me", map[string]any{"password": testPassword}, http.StatusNoContent, nil)
	if _, err := ts.store.UserByUsername(context.Background(), "bob"); err != store.ErrNotFound {
		t.Fatalf("bob still there: %v", err)
	}
}

// Issue #80: the password re-checks count failures like the login.
func TestPasswordRecheckRateLimited(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	bob := ts.register("bob")
	for i := range 5 {
		body := map[string]any{"current_password": "sbagliata!!", "new_password": "una nuova password"}
		if i%2 == 1 {
			r := bob.do(http.MethodDelete, "/me", map[string]any{"password": "sbagliata!!"})
			if r.status != http.StatusUnprocessableEntity {
				t.Fatalf("attempt %d: %d", i, r.status)
			}
			continue
		}
		bob.wantProblem(http.MethodPost, "/me/password", body, http.StatusUnprocessableEntity, codeWrongPassword)
	}
	r := bob.do(http.MethodDelete, "/me", map[string]any{"password": testPassword})
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("6th: %d %s", r.status, r.body)
	}
	ts.clock.Advance(16 * time.Minute)
	bob.must(http.MethodPost, "/me/password", map[string]any{"current_password": testPassword, "new_password": "una nuova password"}, http.StatusNoContent, nil)
}

func TestNewUserHasSystemCategories(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	investments, fees := alice.systemCategory("investments"), alice.systemCategory("investment_fees")
	if investments.Name != "Investimenti" || investments.ParentID != nil || fees.Name != "Spese di gestione" || fees.ParentID == nil || *fees.ParentID != investments.ID {
		t.Fatalf("system categories: %+v %+v", investments, fees)
	}
	if cb := alice.systemCategory("cashback"); cb.Name != "Cashback" || cb.ParentID != nil {
		t.Fatalf("cashback: %+v", cb)
	}
	if n := ts.count(`SELECT COUNT(*) FROM categories WHERE user_id = $1`, alice.user.ID); n != 3 {
		t.Fatalf("%d categories", n)
	}
}

// Issue #23: failures count per user and client address, so wrong
// passwords from one address do not lock the user out of another.
func TestLoginLockoutIsPerAddress(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	ts.api.cfg.ClientIPHeader = "X-Forwarded-For"
	login := func(from, password string) int { return loginFrom(t, ts, from, "alice", password) }
	for i := range loginFailures {
		if got := login("203.0.113.7", "sbagliata!!"); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, got)
		}
	}
	if got := login("203.0.113.7", testPassword); got != http.StatusTooManyRequests {
		t.Fatalf("attacker's address: %d", got)
	}
	if got := login("198.51.100.4", testPassword); got != http.StatusOK {
		t.Fatalf("the user's own address: %d", got)
	}
}

// Issue #23: an unknown name reaches 429 at the same counts as an existing
// user, so the limit does not tell which names exist.
func TestLoginLimitsSameForUnknownNames(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	ts.api.cfg.ClientIPHeader = "X-Forwarded-For"
	for _, name := range []string{"alice", "nessuno"} {
		for i := range loginFailures {
			if got := loginFrom(t, ts, "203.0.113.9", name, "sbagliata!!"); got != http.StatusUnauthorized {
				t.Fatalf("%s attempt %d: %d", name, i, got)
			}
		}
		if got := loginFrom(t, ts, "203.0.113.9", name, "sbagliata!!"); got != http.StatusTooManyRequests {
			t.Fatalf("%s 6th: %d", name, got)
		}
		if got := loginFrom(t, ts, "198.51.100.9", name, "sbagliata!!"); got != http.StatusUnauthorized {
			t.Fatalf("%s from another address: %d", name, got)
		}
		ts.clock.Advance(time.Minute) // stay under the per-address limit
	}
}

func loginFrom(t *testing.T, ts *testServer, from, username, password string) int {
	t.Helper()
	body := strings.NewReader(`{"username":"` + username + `","password":"` + password + `"}`)
	req, _ := http.NewRequest(http.MethodPost, ts.srv.URL+"/api/v1/auth/login", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ts.srv.URL)
	req.Header.Set("X-Forwarded-For", from)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// Issue #101: a reset code is spent once, expires after 24 hours, revokes
// the user's tokens, and only an administrator can make one.
func TestResetCode(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	script := bob.tokenClient("read")
	bob.wantProblem(http.MethodPost, "/users/"+alice.user.ID+"/reset-code", nil, http.StatusForbidden, codeForbidden)
	var reset struct{ Code string }
	alice.must(http.MethodPost, "/users/"+bob.user.ID+"/reset-code", nil, http.StatusCreated, &reset)
	ts.browser().wantProblem(http.MethodPost, "/auth/reset", map[string]any{"username": "bob", "code": "ZZZZ-ZZZZ-ZZZZ", "new_password": "una password nuova"},
		http.StatusUnauthorized, "reset_code_invalid")
	ts.browser().wantProblem(http.MethodPost, "/auth/reset", map[string]any{"username": "nessuno", "code": reset.Code, "new_password": "una password nuova"},
		http.StatusUnauthorized, "reset_code_invalid")
	b := ts.browser()
	b.must(http.MethodPost, "/auth/reset", map[string]any{"username": "bob", "code": reset.Code, "new_password": "una password nuova"}, http.StatusOK, nil)
	b.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
	script.wantProblem(http.MethodGet, "/accounts", nil, http.StatusUnauthorized, codeUnauthorized)
	ts.browser().wantProblem(http.MethodPost, "/auth/reset", map[string]any{"username": "bob", "code": reset.Code, "new_password": "un'altra password"},
		http.StatusUnauthorized, "reset_code_invalid")

	alice.must(http.MethodPost, "/users/"+bob.user.ID+"/reset-code", nil, http.StatusCreated, &reset)
	ts.clock.Advance(25 * time.Hour)
	ts.browser().wantProblem(http.MethodPost, "/auth/reset", map[string]any{"username": "bob", "code": reset.Code, "new_password": "una password nuova"},
		http.StatusUnauthorized, "reset_code_invalid")
}

// Issue #101: a password change revokes the API tokens only when asked.
func TestPasswordChangeRevokesTokensWhenAsked(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read")
	alice.must(http.MethodPost, "/me/password", map[string]any{"current_password": testPassword, "new_password": "seconda password lunga"}, http.StatusNoContent, nil)
	script.must(http.MethodGet, "/accounts", nil, http.StatusOK, nil)
	alice.must(http.MethodPost, "/me/password", map[string]any{"current_password": "seconda password lunga", "new_password": "terza password lunga", "revoke_tokens": true}, http.StatusNoContent, nil)
	script.wantProblem(http.MethodGet, "/accounts", nil, http.StatusUnauthorized, codeUnauthorized)
}

// Issue #102: the app counts days in the server's time zone, given here.
func TestAuthConfigGivesTimeZone(t *testing.T) {
	ts := newTestServer(t)
	var cfg struct {
		Registration string `json:"registration"`
		TimeZone     string `json:"time_zone"`
	}
	ts.browser().must(http.MethodGet, "/auth/config", nil, http.StatusOK, &cfg)
	if cfg.TimeZone != ts.api.cfg.Location.String() || cfg.TimeZone == "" {
		t.Fatalf("%+v", cfg)
	}
}

// Each user picks the interface language; it is saved on the account, read
// back from /me, and null leaves the choice to the browser (issue #154).
func TestMeLanguage(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	var me store.User
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &me)
	if me.Language != nil {
		t.Fatalf("new user language %v", *me.Language)
	}
	alice.must(http.MethodPatch, "/me", map[string]any{"language": "de"}, http.StatusOK, &me)
	if me.Language == nil || *me.Language != "de" {
		t.Fatalf("patched %+v", me)
	}
	alice.must(http.MethodGet, "/me", nil, http.StatusOK, &me)
	if me.Language == nil || *me.Language != "de" {
		t.Fatalf("read back %+v", me)
	}
	p := alice.wantProblem(http.MethodPatch, "/me", map[string]any{"language": "pt"}, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "language" || p.Errors[0].Code != "invalid" {
		t.Fatalf("%+v", p.Errors)
	}
	alice.must(http.MethodPatch, "/me", map[string]any{"language": nil}, http.StatusOK, &me)
	if me.Language != nil {
		t.Fatalf("cleared %+v", me)
	}
}
