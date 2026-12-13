package api

import (
	"net/http"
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
