package api

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/push"
)

// scriptedPush is a push service whose answers the test decides: it
// counts the attempts, can refuse them, and can hold the first one.
type scriptedPush struct {
	mu       sync.Mutex
	attempts int
	refuse   bool
	hold     chan struct{} // the first attempt waits for it to close
	started  chan struct{}
}

func (s *scriptedPush) Send(context.Context, push.Subscription, []byte) (bool, error) {
	s.mu.Lock()
	s.attempts++
	first, refuse := s.attempts == 1, s.refuse
	s.mu.Unlock()
	if first && s.hold != nil {
		s.started <- struct{}{}
		<-s.hold
	}
	if refuse {
		return false, errors.New("push service answered 500")
	}
	return false, nil
}

func (s *scriptedPush) count() int { s.mu.Lock(); defer s.mu.Unlock(); return s.attempts }

// overBudgetUser gives alice a device and a budget over its amount, with
// the notifier off during the writes: the test runs its passes itself.
func overBudgetUser(t *testing.T) (*testServer, *client, *scriptedPush, func()) {
	ts, alice, _, n := pushWorld(t)
	ts.api.notifier = nil
	alice.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/abc"), http.StatusCreated, nil)
	acc := alice.account("Conto corrente", "cash", "current", 0)
	svago := alice.category("Svago", "")
	alice.must(http.MethodPost, "/budgets", map[string]any{"category_id": svago.ID, "period": "month", "start": "2026-11-01",
		"amounts": []map[string]any{{"from": "2026-11-01", "amount": 10000}}}, http.StatusCreated, nil)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -12000, "category_id": svago.ID})
	s := &scriptedPush{}
	n.Sender = s
	return ts, alice, s, func() { n.Budgets(context.Background(), alice.user.ID) }
}

// Issue #211: a message every device refused is not tried again on each
// write, but it is tried again later, and once taken it is not sent again.
func TestRefusedMessageIsNotRetriedOnEveryWrite(t *testing.T) {
	ts, _, s, pass := overBudgetUser(t)
	s.refuse = true
	for range 5 {
		pass()
	}
	if got := s.count(); got != 1 {
		t.Fatalf("%d attempts in five passes, want 1", got)
	}
	ts.clock.Advance(time.Hour)
	pass()
	if got := s.count(); got != 2 {
		t.Fatalf("%d attempts after a while, want 2", got)
	}
	s.mu.Lock()
	s.refuse = false
	s.mu.Unlock()
	ts.clock.Advance(time.Hour)
	pass()
	ts.clock.Advance(time.Hour)
	pass()
	pass()
	if got := s.count(); got != 3 {
		t.Fatalf("%d attempts once taken, want 3", got)
	}
}

// Issue #211: while a pass runs, at most one more waits for each user;
// further writes add nothing.
func TestAtMostOnePassWaitsPerUser(t *testing.T) {
	_, _, s, pass := overBudgetUser(t)
	s.hold, s.started = make(chan struct{}), make(chan struct{}, 1)
	go pass()
	select {
	case <-s.started: // the first pass is sending, and holds the notifier
	case <-time.After(5 * time.Second):
		t.Fatal("the first pass did not send")
	}
	var returned atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			pass()
			returned.Add(1)
		})
	}
	deadline := time.Now().Add(5 * time.Second)
	for returned.Load() < 19 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if got := returned.Load(); got != 19 {
		t.Fatalf("%d of 20 writes left at once, want 19 (one waits)", got)
	}
	close(s.hold)
	wg.Wait()
}
