package api

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// Issue #273: a payment that arrives before its due date is recorded on the
// day it arrived; its due date does not post again and the others stay.
func TestPostNextDueDateEarly(t *testing.T) {
	for _, auto := range []bool{true, false} {
		ts := newTestServer(t) // 2026-11-30
		alice := ts.register("alice").tokenClient("read-write")
		conto := alice.account("Conto corrente", "cash", "current", 0)
		s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": 200000, "description": "Stipendio",
			"start_date": "2026-12-04", "auto_post": auto})
		path := "/recurring/" + s.ID + "/occurrences"

		// Only the next one, on a day that has come.
		for _, body := range []map[string]any{
			{"due_date": "2026-12-04"},
			{"due_date": "2026-12-04", "date": "2026-12-01"},
			{"due_date": "2027-01-04", "date": "2026-11-30"},
		} {
			alice.wantProblem(http.MethodPost, path, body, http.StatusUnprocessableEntity, "due_date_in_future")
		}

		var o store.Occurrence
		early := map[string]any{"due_date": "2026-12-04", "date": "2026-11-30", "amount": 201000}
		alice.must(http.MethodPost, path, early, http.StatusCreated, &o)
		if o.State != store.OccurrencePosted || o.DueDate.String() != "2026-12-04" || o.Date.String() != "2026-11-30" || o.Amount == nil || *o.Amount != 201000 {
			t.Fatalf("%+v", o)
		}
		alice.wantProblem(http.MethodPost, path, early, http.StatusConflict, "occurrence_already_handled")
		alice.must(http.MethodGet, "/recurring/"+s.ID, nil, http.StatusOK, &s)
		if s.NextDue == nil || s.NextDue.String() != "2027-01-04" {
			t.Fatalf("next due %v", s.NextDue)
		}

		ts.clock.Advance(4 * 24 * time.Hour) // 2026-12-04
		if posted, pending := ts.runner().RunOnce(context.Background()); posted+pending != 0 {
			t.Fatalf("the due date came back: %d posted, %d pending", posted, pending)
		}
		ts.clock.Advance(31 * 24 * time.Hour) // 2027-01-04
		if posted, pending := ts.runner().RunOnce(context.Background()); posted+pending != 1 {
			t.Fatalf("the following one: %d posted, %d pending", posted, pending)
		}
	}
}

// What is due and not stored yet (the daily run has still to come) is
// handled before the next due date is posted early, not lost behind it.
func TestPostEarlyHandlesWhatIsDueFirst(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra",
		"start_date": "2026-12-02", "unit": "week"})
	ts.clock.Advance(3 * 24 * time.Hour) // 2026-12-03, no run since
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-12-09", "date": "2026-12-03"}, http.StatusCreated, nil)
	if got := dated(alice.list("account=" + conto.ID)); !slices.Equal(got, []string{"2026-12-03", "2026-12-02"}) {
		t.Fatalf("movements on %v", got)
	}
}

// A series rescheduled after a due date was posted early keeps the new due
// dates that fall before that one.
func TestRescheduleAfterPostingEarly(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice").tokenClient("read-write")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Corso", "start_date": "2026-12-15"})
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-12-15", "date": "2026-11-30"}, http.StatusCreated, nil)
	// Every week from the 1st: 1, 8, 15 (already posted), 22 December.
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"unit": "week", "start_date": "2026-12-01", "anchor_date": "2026-12-01"}, http.StatusOK, &s)
	if s.NextDue == nil || s.NextDue.String() != "2026-12-01" {
		t.Fatalf("next due %v", s.NextDue)
	}
	next := map[string]string{"2026-12-01": "2026-12-08", "2026-12-08": "2026-12-22"}
	for day := 1; day <= 22; day++ {
		ts.clock.Advance(24 * time.Hour)
		ts.runner().RunOnce(context.Background())
		alice.must(http.MethodGet, "/recurring/"+s.ID, nil, http.StatusOK, &s)
		if want, ok := next[ts.api.today().String()]; ok && s.NextDue.String() != want {
			t.Fatalf("on %s next due %v, want %s", ts.api.today(), s.NextDue, want)
		}
	}
	if got := dated(alice.list("account=" + conto.ID)); !slices.Equal(got, []string{"2026-12-22", "2026-12-08", "2026-12-01", "2026-11-30"}) {
		t.Fatalf("movements on %v", got)
	}
}

// A paused series has no next due date to post early.
func TestPostEarlyNotWhilePaused(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "start_date": "2026-12-04", "active": false})
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-12-04", "date": "2026-11-30"}, http.StatusUnprocessableEntity, "due_date_in_future")
}
