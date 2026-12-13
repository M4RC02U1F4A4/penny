package api

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

// Issue #210: disabling a user ends their notifications with their
// sessions.
func TestDisablingAUserDeletesTheirPushSubscriptions(t *testing.T) {
	ts, admin, _, _ := pushWorld(t)
	bob := ts.register("bob")
	bob.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/bob"), http.StatusCreated, nil)
	admin.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/alice"), http.StatusCreated, nil)

	admin.must(http.MethodPatch, "/users/"+bob.user.ID, map[string]any{"disabled": true}, http.StatusOK, nil)
	if n := ts.count(`SELECT COUNT(*) FROM push_subscriptions WHERE user_id = $1`, bob.user.ID); n != 0 {
		t.Fatalf("%d subscriptions left to a disabled user", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM push_subscriptions WHERE user_id = $1`, admin.user.ID); n != 1 {
		t.Fatalf("the administrator has %d subscriptions, want 1", n)
	}
}

// Issue #210: whoever uses the browser after a logout does not find the
// picture in its cache: logout asks the browser to drop its cache, and the
// picture is kept there a day at most.
func TestLogoutClearsTheCacheAndThePictureIsShortLived(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPut, "/me/avatar", map[string]any{"image": base64.StdEncoding.EncodeToString(tinyPNG(t))}, http.StatusNoContent, nil)
	r := alice.must(http.MethodGet, "/me/avatar", nil, http.StatusOK, nil)
	if got := r.header.Get("Cache-Control"); got != "private, max-age=86400" {
		t.Fatalf("picture Cache-Control %q", got)
	}
	r = alice.must(http.MethodPost, "/auth/logout", nil, http.StatusNoContent, nil)
	if got := r.header.Get("Clear-Site-Data"); got != `"cache"` {
		t.Fatalf("logout Clear-Site-Data %q", got)
	}
}

// Issue #210: the administrator's PATCH of a user does not tell when their
// picture changed, as the list does not (issue #183).
func TestAdminPatchHidesAvatarAt(t *testing.T) {
	ts := newTestServer(t)
	admin := ts.register("alice")
	bob := ts.register("bob")
	bob.must(http.MethodPut, "/me/avatar", map[string]any{"image": base64.StdEncoding.EncodeToString(tinyPNG(t))}, http.StatusNoContent, nil)
	r := admin.must(http.MethodPatch, "/users/"+bob.user.ID, map[string]any{"display_name": "Bob"}, http.StatusOK, nil)
	if strings.Contains(string(r.body), "avatar_at") {
		t.Fatalf("PATCH answered %s", r.body)
	}
}

// sessionCookieOf is the session cookie an answer sets.
func sessionCookieOf(t *testing.T, r response) *http.Cookie {
	t.Helper()
	cks := (&http.Response{Header: r.header}).Cookies()
	if len(cks) != 1 {
		t.Fatalf("cookies %v", cks)
	}
	return cks[0]
}

// Issue #210: with secure cookies the session cookie has the __Host-
// prefix, so a sibling host of the same parent domain cannot plant one;
// an unprefixed cookie is not read. Without them (plain http) it keeps
// its old name, which the browser would refuse with the prefix.
func TestSessionCookieName(t *testing.T) {
	ts := newTestServer(t)
	ts.register("alice")
	ts.api.cfg.SecureCookies = true
	bob := ts.browser()
	reg := map[string]any{"username": "bob", "password": testPassword}
	if err := ts.store.SetRegistrationOpen(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	ck := sessionCookieOf(t, bob.must(http.MethodPost, "/auth/register", reg, http.StatusCreated, nil))
	if ck.Name != "__Host-penny_session" || !ck.Secure || ck.Path != "/" || ck.Domain != "" || !ck.HttpOnly {
		t.Fatalf("cookie %+v", ck)
	}
	me := func(name string) int {
		req, _ := http.NewRequest(http.MethodGet, ts.srv.URL+Prefix+"/me", nil)
		req.AddCookie(&http.Cookie{Name: name, Value: ck.Value})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := me("__Host-penny_session"); got != http.StatusOK {
		t.Fatalf("with the prefixed cookie: %d", got)
	}
	if got := me("penny_session"); got != http.StatusUnauthorized {
		t.Fatalf("with an unprefixed cookie: %d", got)
	}
	out := sessionCookieOf(t, bob.do(http.MethodPost, "/auth/logout", nil))
	if out.Name != "__Host-penny_session" || out.MaxAge >= 0 {
		t.Fatalf("logout cookie %+v", out)
	}

	ts.api.cfg.SecureCookies = false
	carol := ts.browser()
	reg["username"] = "carol"
	ck = sessionCookieOf(t, carol.must(http.MethodPost, "/auth/register", reg, http.StatusCreated, nil))
	if ck.Name != "penny_session" || ck.Secure {
		t.Fatalf("plain http cookie %+v", ck)
	}
}
