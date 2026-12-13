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
