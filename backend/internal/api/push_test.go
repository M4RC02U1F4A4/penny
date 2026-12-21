package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/notify"
	"github.com/M4RC02U1F4A4/penny/backend/internal/push"
	"github.com/M4RC02U1F4A4/penny/backend/internal/recurring"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// fakePush is a push service: it keeps what it was sent, and can say a
// device is gone.
type fakePush struct {
	mu   sync.Mutex
	got  []notify.Message
	gone map[string]bool
	sent chan struct{}
}

func (f *fakePush) Send(_ context.Context, sub push.Subscription, payload []byte) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[sub.Endpoint] {
		return true, nil
	}
	var m notify.Message
	_ = json.Unmarshal(payload, &m)
	f.got = append(f.got, m)
	select {
	case f.sent <- struct{}{}:
	default:
	}
	return false, nil
}

func (f *fakePush) messages() []notify.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]notify.Message{}, f.got...)
}

func pushWorld(t *testing.T) (*testServer, *client, *fakePush, *notify.Notifier) {
	ts := newTestServer(t)
	f := &fakePush{gone: map[string]bool{}, sent: make(chan struct{}, 16)}
	n := &notify.Notifier{Store: ts.store, Sender: f, Loc: ts.api.cfg.Location, Now: ts.clock.Now, Log: slog.New(slog.DiscardHandler)}
	keys, _ := push.NewKeys()
	ts.api.notifier, ts.api.pushPublicKey = n, keys.Public()
	return ts, ts.register("alice"), f, n
}

func device(endpoint string) map[string]any {
	ua := make([]byte, 65)
	ua[0] = 4
	return map[string]any{"endpoint": endpoint, "keys": map[string]any{"p256dh": base64.RawURLEncoding.EncodeToString(ua), "auth": base64.RawURLEncoding.EncodeToString(make([]byte, 16))},
		"label": "Chrome su Android", "language": "it"}
}

// A browser subscribes with the server's key; only known push services are
// accepted, so the server never calls anything else (issue #156).
func TestPushSubscriptions(t *testing.T) {
	ts, alice, _, _ := pushWorld(t)
	var key struct {
		PublicKey string `json:"public_key"`
	}
	alice.must(http.MethodGet, "/push/key", nil, http.StatusOK, &key)
	if key.PublicKey != ts.api.pushPublicKey {
		t.Fatalf("key %q", key.PublicKey)
	}
	var sub store.PushSubscription
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, &sub)
	for _, bad := range []string{"http://fcm.googleapis.com/fcm/send/abc", "https://192.168.1.10/push", "https://penny.example.org/x"} {
		p := alice.wantProblem(http.MethodPost, "/push/subscriptions", device(bad), http.StatusUnprocessableEntity, codeValidationFailed)
		if p.Errors[0].Field != "endpoint" {
			t.Fatalf("%s: %+v", bad, p.Errors)
		}
	}
	// The same browser again replaces itself.
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, &sub)
	var list struct{ Items []store.PushSubscription }
	alice.must(http.MethodGet, "/push/subscriptions", nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Label != "Chrome su Android" {
		t.Fatalf("list %+v", list.Items)
	}
	bob := ts.register("bob")
	bob.wantProblem(http.MethodDelete, "/push/subscriptions/"+sub.ID, nil, http.StatusNotFound, codeNotFound)
	alice.must(http.MethodDelete, "/push/subscriptions/"+sub.ID, nil, http.StatusNoContent, nil)
	var me store.User
	alice.must(http.MethodPatch, "/me", map[string]any{"notifications": map[string]any{"pace": true, "due": false}}, http.StatusOK, &me)
	if me.Notifications != (store.Notifications{Due: false, Over: true, Pace: true}) {
		t.Fatalf("notifications %+v", me.Notifications)
	}
}

// One message per payment to confirm, once; nothing for one posted by
// itself; a device whose push service says it is gone is forgotten.
func TestPushDuePayments(t *testing.T) {
	ts, alice, f, n := pushWorld(t)
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, nil)
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -7920, "description": "Bolletta luce", "start_date": "2026-12-01", "auto_post": false})
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": 286000, "description": "Stipendio", "start_date": "2026-12-01", "auto_post": false})
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -999, "description": "Musica", "start_date": "2026-12-01"})
	ts.clock.Advance(24 * time.Hour)
	runner := &recurring.Runner{Store: ts.store, Loc: ts.api.cfg.Location, Now: ts.clock.Now, Log: slog.New(slog.DiscardHandler)}
	runner.RunOnce(context.Background())
	n.Run(context.Background())
	got := f.messages()
	if len(got) != 2 || got[0].Title != "Da confermare: Bolletta luce" || got[0].Body != "Conto corrente" || got[0].URL != "/ricorrenze" || got[1].Title != "Da confermare: Stipendio" {
		t.Fatalf("messages %+v", got)
	}
	n.Run(context.Background())
	if len(f.messages()) != 2 {
		t.Fatalf("sent again: %+v", f.messages())
	}
	f.gone["https://fcm.googleapis.com/fcm/send/abc"] = true
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "description": "Edicola", "start_date": "2026-12-01", "auto_post": false})
	n.Run(context.Background())
	var list struct{ Items []store.PushSubscription }
	alice.must(http.MethodGet, "/push/subscriptions", nil, http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Fatalf("gone device kept: %+v", list.Items)
	}
}

// A movement that takes a budget over its amount sends one message for
// the period, in the user's language.
func TestPushBudgetOver(t *testing.T) {
	_, alice, f, _ := pushWorld(t)
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, nil)
	alice.must(http.MethodPatch, "/me", map[string]any{"language": "en"}, http.StatusOK, nil)
	acc := alice.account("Conto corrente", "cash", "current", 0)
	svago := alice.category("Svago", "")
	alice.must(http.MethodPost, "/budgets", map[string]any{"category_id": svago.ID, "period": "month", "start": "2026-11-01",
		"amounts": []map[string]any{{"from": "2026-11-01", "amount": 10000}}}, http.StatusCreated, nil)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -6000, "category_id": svago.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6000, "category_id": svago.ID})
	select {
	case <-f.sent:
	case <-time.After(3 * time.Second):
		t.Fatal("no message")
	}
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-30", "amount": -500, "category_id": svago.ID})
	time.Sleep(200 * time.Millisecond)
	got := f.messages()
	if len(got) != 1 || got[0].Title != "Over budget" || got[0].Body != "Svago" || got[0].URL != "/budget" {
		t.Fatalf("messages %+v", got)
	}
}

// Issue #252: every route that changes what was spent checks the budgets.
func TestPushBudgetOverAfterConfirmAndMove(t *testing.T) {
	_, alice, f, _ := pushWorld(t)
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, nil)
	acc := alice.account("Conto corrente", "cash", "current", 0)
	told := func(what string) {
		t.Helper()
		select {
		case <-f.sent:
		case <-time.After(3 * time.Second):
			t.Fatalf("no message after %s", what)
		}
	}
	bollette := alice.category("Bollette", "")
	alice.budget(monthlyBody(bollette.ID, "2026-11-01", 5000))
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -6000, "category_id": bollette.ID, "start_date": "2026-11-30", "auto_post": false})
	time.Sleep(200 * time.Millisecond) // the checks of the writes above
	alice.must(http.MethodPost, "/occurrences/"+*alice.occurrences(s.ID, "from=2026-11-30&to=2026-11-30")[0].ID+"/confirm", map[string]any{}, http.StatusOK, nil)
	told("a confirmed payment")

	svago, giochi := alice.category("Svago", ""), alice.category("Giochi", "")
	alice.budget(monthlyBody(svago.ID, "2026-11-01", 5000))
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6000, "category_id": giochi.ID})
	time.Sleep(200 * time.Millisecond)
	alice.must(http.MethodPost, "/categories/"+giochi.ID+"/delete", map[string]any{"move_to": svago.ID}, http.StatusNoContent, nil)
	told("moving a category's expenses")
}

func TestMovesBudgets(t *testing.T) {
	for pattern, want := range map[string]bool{"/transactions": true, "/occurrences/{id}/confirm": true, "/owed/{id}/link": true, "/categories/{id}/delete": true,
		"/me": false, "/goals": false, "/push/subscriptions": false} {
		if movesBudgets(pattern) != want {
			t.Errorf("%s: %v", pattern, !want)
		}
	}
}
