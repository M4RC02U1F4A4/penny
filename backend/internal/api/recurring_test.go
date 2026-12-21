package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/recurring"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) series(body map[string]any) store.Series {
	c.ts.t.Helper()
	var s store.Series
	c.must(http.MethodPost, "/recurring", body, http.StatusCreated, &s)
	return s
}

func (c *client) occurrences(seriesID, query string) []store.Occurrence {
	c.ts.t.Helper()
	var out struct{ Items []store.Occurrence }
	c.must(http.MethodGet, "/recurring/"+seriesID+"/occurrences?"+query, nil, http.StatusOK, &out)
	return out.Items
}

func (ts *testServer) runner() *recurring.Runner {
	return &recurring.Runner{Store: ts.store, Loc: ts.api.cfg.Location, Now: ts.clock.Now, Log: slog.New(slog.DiscardHandler)}
}

func states(os []store.Occurrence) map[string]string {
	out := map[string]string{}
	for _, o := range os {
		out[o.DueDate.String()] = o.State
	}
	return out
}

func TestAutoPostPosts(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	card := alice.account("Carta di credito", "cash", "credit_card", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": card.ID, "amount": -1199, "description": "Telefono", "start_date": "2026-11-30", "merchant": "Operatore telefonico"})
	if s.NextDue == nil || s.NextDue.String() != "2026-12-30" {
		t.Fatalf("next due %v", s.NextDue)
	}
	p := alice.list("account=" + card.ID)
	if len(p.Items) != 1 || p.Items[0].Amount != -1199 || p.Items[0].Date.String() != "2026-11-30" {
		t.Fatalf("not posted today: %+v", p.Items)
	}
	ts.clock.Advance(31 * 24 * time.Hour)
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 1 {
		t.Fatalf("posted %d", posted)
	}
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 0 {
		t.Fatalf("second run posted %d", posted)
	}
}

func TestManualStaysPending(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": 286000, "description": "Stipendio", "start_date": "2026-11-30", "auto_post": false})
	if len(s.Pending) != 1 {
		t.Fatalf("pending %+v", s.Pending)
	}
	if p := alice.list(""); len(p.Items) != 0 {
		t.Fatal("posted although manual")
	}
	var o store.Occurrence
	alice.must(http.MethodPost, "/occurrences/"+*s.Pending[0].ID+"/confirm", map[string]any{"amount": 291000, "date": "2026-12-01"}, http.StatusOK, &o)
	if o.State != store.OccurrencePosted || o.DueDate.String() != "2026-11-30" || o.TransactionID == nil {
		t.Fatalf("%+v", o)
	}
	var tr store.Transaction
	alice.must(http.MethodGet, "/transactions/"+*o.TransactionID, nil, http.StatusOK, &tr)
	if tr.Amount != 291000 || tr.Date.String() != "2026-12-01" {
		t.Fatalf("%+v", tr)
	}
	alice.wantProblem(http.MethodPost, "/occurrences/"+*o.ID+"/confirm", nil, http.StatusConflict, "occurrence_already_handled")
	alice.wantProblem(http.MethodPost, "/occurrences/"+*o.ID+"/skip", nil, http.StatusConflict, "occurrence_already_handled")
}

func TestSkip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -5000, "start_date": "2026-11-30", "auto_post": false})
	var o store.Occurrence
	alice.must(http.MethodPost, "/occurrences/"+*s.Pending[0].ID+"/skip", nil, http.StatusOK, &o)
	if o.State != store.OccurrenceSkipped {
		t.Fatal(o.State)
	}
	if got := alice.occurrences(s.ID, "from=2026-11-01&to=2027-01-31"); len(got) != 3 || got[0].State != "skipped" || got[1].State != "upcoming" {
		t.Fatalf("%+v", got)
	}
}

func TestNeverBeforeCreation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -40000, "description": "Affitto", "start_date": "2026-09-01"})
	if n := ts.count(`SELECT COUNT(*) FROM occurrences`); n != 0 {
		t.Fatalf("%d stored", n)
	}
	got := states(alice.occurrences(s.ID, "from=2026-08-01&to=2026-12-31"))
	want := map[string]string{"2026-09-01": "none", "2026-10-01": "none", "2026-11-01": "none", "2026-12-01": "upcoming"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%v", got)
		}
	}
	// By hand.
	var o store.Occurrence
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-01"}, http.StatusCreated, &o)
	if o.State != store.OccurrencePosted {
		t.Fatalf("%+v", o)
	}
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-01"}, http.StatusConflict, "occurrence_already_handled")
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-02"}, http.StatusUnprocessableEntity, "not_a_due_date")
	// The run does not post the older dates after a hand-posted one either.
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 0 {
		t.Fatalf("run posted %d", posted)
	}
}

func TestRunTwiceConcurrently(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2026-11-30", "every_n": 1, "unit": "day"})
	ts.clock.Advance(10 * 24 * time.Hour)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { ts.runner().RunOnce(context.Background()) })
	}
	wg.Wait()
	if n := ts.count(`SELECT COUNT(*) FROM transactions`); n != 11 {
		t.Fatalf("%d transactions for 11 due dates", n)
	}
}

func TestCatchUpAfterDowntime(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "start_date": "2026-11-05"})
	script := alice.tokenClient("read")   // the session would expire meanwhile
	ts.clock.Advance(92 * 24 * time.Hour) // 2027-03-02
	posted, _ := ts.runner().RunOnce(context.Background())
	if posted != 3 {
		t.Fatalf("posted %d", posted)
	}
	p := script.list("")
	want := []string{"2027-02-05", "2027-01-05", "2026-12-05"}
	for i, it := range p.Items {
		if it.Date.String() != want[i] {
			t.Fatalf("%d: %s", i, it.Date)
		}
	}
}

func TestCatchUpIsBounded(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1, "start_date": "2026-11-30", "unit": "day"})
	ts.clock.Advance(10 * 365 * 24 * time.Hour)
	if posted, _ := ts.runner().RunOnce(context.Background()); posted > 401 {
		t.Fatalf("posted %d after ten years", posted)
	}
}

func TestRunUsesLocalToday(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2026-12-01"})
	ts.clock.Advance(13*time.Hour + 30*time.Minute) // 2026-11-30T23:30Z, 00:30 of the 1st in Rome
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 1 {
		t.Fatalf("posted %d", posted)
	}
	if p := alice.list(""); p.Items[0].Date.String() != "2026-12-01" {
		t.Fatalf("dated %s", p.Items[0].Date)
	}
}

func TestPausedSeriesStops(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2026-12-01"})
	var paused store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"active": false}, http.StatusOK, &paused)
	if paused.NextDue != nil {
		t.Fatal("paused series has a next date")
	}
	ts.clock.Advance(60 * 24 * time.Hour)
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 0 {
		t.Fatalf("paused series posted %d", posted)
	}
}

func TestDeleteSeriesKeepsPosted(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2026-11-30"})
	alice.must(http.MethodDelete, "/recurring/"+s.ID, nil, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions`); n != 1 {
		t.Fatalf("%d transactions", n)
	}
}

func TestTransferSeriesPostsTransferWithFee(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	pension := alice.account("Fondo pensione", "investment", "pension", 0)
	alice.series(map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": pension.ID, "amount": 20000, "fee": 100, "start_date": "2026-11-30", "note": "Versamento"})
	var page store.TransferPage
	alice.must(http.MethodGet, "/transfers", nil, http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].Fee != 100 || len(page.Items[0].LegIDs) != 3 || *page.Items[0].FeeCostAccountID != pension.ID {
		t.Fatalf("%+v", page.Items)
	}
	alice.wantProblem(http.MethodPost, "/recurring", map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": acc.ID, "amount": 1, "start_date": "2026-12-01"},
		http.StatusUnprocessableEntity, "transfer_same_account")
}

// A transfer series checks its fee like a transfer does: who pays it and
// whose cost it is must be one of the two accounts, and are ignored when
// there is no fee.
func TestTransferSeriesFeeChecks(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	broker := alice.account("Conto titoli", "investment", "brokerage", 0)
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": cash.ID, "amount": 5000, "start_date": "2027-01-01"}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"fee": 100, "fee_account_id": broker.ID}),
		http.StatusUnprocessableEntity, "fee_payer_invalid")
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"fee": 100, "fee_cost_account_id": broker.ID}),
		http.StatusUnprocessableEntity, "fee_cost_not_changeable")
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"fee": 100, "fee_cost_account_id": cash.ID}),
		http.StatusUnprocessableEntity, "fee_cost_not_changeable")
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"fee": 100, "fee_account_id": "missing"}),
		http.StatusNotFound, codeNotFound)
	// Between a cash account and an investment the fee is the investment's
	// cost: naming the investment is allowed, naming the cash side is not.
	alice.series(base(map[string]any{"to_account_id": broker.ID, "fee": 100, "fee_cost_account_id": broker.ID}))
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"to_account_id": broker.ID, "fee": 100, "fee_cost_account_id": acc.ID}),
		http.StatusUnprocessableEntity, "fee_cost_not_changeable")
	// With no fee, as for a transfer, the fee accounts are not looked at.
	alice.series(base(map[string]any{"fee_account_id": broker.ID, "fee_cost_account_id": broker.ID}))
	// The fee payer is checked on the other side too.
	alice.series(base(map[string]any{"fee": 100, "fee_account_id": cash.ID}))
}

func TestAccountInUseBySeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -100, "start_date": "2027-01-01"})
	alice.wantProblem(http.MethodDelete, "/accounts/"+acc.ID, nil, http.StatusConflict, "account_in_use")
}

func TestSeriesValidation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	p := alice.wantProblem(http.MethodPost, "/recurring", map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": 0, "unit": "fortnight", "every_n": 0},
		http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 4 {
		t.Fatalf("%+v", p.Errors)
	}
}

// Issue #22: resuming a paused series posts nothing for the time it was
// paused; it carries on from the resume day.
func TestResumeDoesNotCatchUp(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1000, "start_date": "2026-11-30"})
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"active": false}, http.StatusOK, nil)
	alice = alice.tokenClient("read-write") // the session would expire meanwhile
	ts.clock.Advance(92 * 24 * time.Hour)   // 2027-03-02
	var resumed store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"active": true}, http.StatusOK, &resumed)
	if p := alice.list("account=" + acc.ID); len(p.Items) != 1 {
		t.Fatalf("resume posted the paused months: %d items", len(p.Items))
	}
	if resumed.NextDue == nil || resumed.NextDue.String() != "2027-03-30" {
		t.Fatalf("next due %v", resumed.NextDue)
	}
	if got := states(alice.occurrences(s.ID, "from=2026-12-01&to=2027-02-28")); got["2026-12-30"] != store.OccurrenceNone || got["2027-01-30"] != store.OccurrenceNone {
		t.Fatalf("paused months listed as %v", got)
	}
	ts.clock.Advance(28 * 24 * time.Hour) // 2027-03-30
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 1 {
		t.Fatalf("posted %d after resuming", posted)
	}
}

// Issue #22: moving a series' day changes only what comes next: a new due
// date already past is not posted.
func TestRescheduleDoesNotBackfill(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1000, "start_date": "2026-11-30"})
	alice = alice.tokenClient("read-write") // the session would expire meanwhile
	ts.clock.Advance(20 * 24 * time.Hour)   // 2026-12-20
	var moved store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"anchor_date": "2026-12-10"}, http.StatusOK, &moved)
	if p := alice.list("account=" + acc.ID); len(p.Items) != 1 {
		t.Fatalf("reschedule posted a past date: %d items", len(p.Items))
	}
	if moved.NextDue == nil || moved.NextDue.String() != "2027-01-10" {
		t.Fatalf("next due %v", moved.NextDue)
	}
	// Changing something else (the amount) leaves the schedule alone.
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"amount": -1200}, http.StatusOK, &moved)
	if moved.PostsFrom == nil || moved.PostsFrom.String() != "2026-12-20" {
		t.Fatalf("posts_from %v", moved.PostsFrom)
	}
}

// Issue #25: a non-positive amount on a transfer occurrence is a 422,
// not a 500 from the database.
func TestTransferOccurrenceRefusesNonPositiveAmount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	pension := alice.account("Fondo pensione", "investment", "pension", 0)
	s := alice.series(map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": pension.ID, "amount": 20000, "start_date": "2026-10-30", "auto_post": false})
	if len(s.Pending) != 1 {
		t.Fatalf("pending %+v", s.Pending)
	}
	alice.wantProblem(http.MethodPost, "/occurrences/"+*s.Pending[0].ID+"/confirm", map[string]any{"amount": -500}, http.StatusUnprocessableEntity, "not_positive")
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-30", "amount": -500}, http.StatusUnprocessableEntity, "not_positive")
}

// Issue #70: a past due date the run never stored is none, not upcoming.
func TestPastUnstoredDateIsNone(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read-write")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "description": "Telefono", "start_date": "2026-11-30"})
	ts.clock.Advance(500 * 24 * time.Hour) // 2028-04-13: the run reaches back 400 days only
	ts.runner().RunOnce(context.Background())
	got := states(script.occurrences(s.ID, "from=2026-12-01&to=2028-05-31"))
	want := map[string]string{"2026-12-30": "none", "2027-01-30": "none", "2027-03-30": "posted", "2028-04-30": "upcoming"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: %q, want %q: %v", k, got[k], v, got)
		}
	}
}

func TestPostByHandRefusesFutureDate(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read-write")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -80000, "description": "Affitto", "start_date": "2026-11-30"})
	script.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2027-02-28"}, http.StatusUnprocessableEntity, "due_date_in_future")
	ts.clock.Advance(62 * 24 * time.Hour) // 2027-01-31
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 2 {
		t.Fatalf("posted %d, want the two due dates before today", posted)
	}
}

// GET /recurring lists the caller's series, oldest first, and never
// another user's.
func TestListSeriesIsPerUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	first := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -80000, "description": "Affitto", "start_date": "2026-12-01"})
	ts.clock.Advance(time.Minute)
	second := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "description": "Telefono", "start_date": "2026-12-05", "auto_post": false})
	bobAcc := bob.account("Conto corrente", "cash", "current", 0)
	bobSeries := bob.series(map[string]any{"kind": "transaction", "account_id": bobAcc.ID, "amount": 286000, "description": "Stipendio", "start_date": "2026-12-27"})

	var list struct{ Items []store.Series }
	alice.must(http.MethodGet, "/recurring", nil, http.StatusOK, &list)
	if len(list.Items) != 2 || list.Items[0].ID != first.ID || list.Items[1].ID != second.ID {
		t.Fatalf("alice: %+v", list.Items)
	}
	if list.Items[1].NextDue == nil || list.Items[1].NextDue.String() != "2026-12-05" || list.Items[1].Pending == nil {
		t.Fatalf("not decorated: %+v", list.Items[1])
	}
	bob.must(http.MethodGet, "/recurring", nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ID != bobSeries.ID {
		t.Fatalf("bob: %+v", list.Items)
	}
}

// A series that fails to post does not stop the run: the others post, and
// the failure is reported.
func TestRunDueSurvivesBrokenSeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	broken := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "description": "Telefono", "start_date": "2026-12-01"})
	alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -80000, "description": "Affitto", "start_date": "2026-12-01"})
	bobAcc := bob.account("Conto corrente", "cash", "current", 0)
	bob.series(map[string]any{"kind": "transaction", "account_id": bobAcc.ID, "amount": 286000, "description": "Stipendio", "start_date": "2026-12-01"})
	// Behind the API's back: a category the server alone assigns, which
	// every post of the series now refuses.
	if _, err := ts.store.DB().Exec(`UPDATE series SET category_id = $1 WHERE id = $2`, alice.systemCategory("investment_fees").ID, broken.ID); err != nil {
		t.Fatal(err)
	}
	ts.clock.Advance(24 * time.Hour) // 2026-12-01
	posted, pending, errs := ts.store.RunDue(context.Background(), civil.MustParse("2026-12-01"))
	if posted != 2 || pending != 0 || len(errs) != 1 {
		t.Fatalf("posted %d, pending %d, errors %v", posted, pending, errs)
	}
	if n := ts.count(`SELECT COUNT(*) FROM occurrences WHERE series_id = $1`, broken.ID); n != 0 {
		t.Fatalf("the broken series stored %d occurrences", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE date = '2026-12-01'`); n != 2 {
		t.Fatalf("%d transactions posted", n)
	}
}

// A series names categories and merchants of its owner only, and never a
// category the server alone assigns.
func TestSeriesCategoryAndMerchantChecks(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "start_date": "2027-01-05"}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"category_id": alice.systemCategory("investments").ID}),
		http.StatusUnprocessableEntity, "category_not_assignable")
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"category_id": bob.category("Abbonamenti", "").ID}),
		http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"merchant_id": bob.merchant("Operatore telefonico").ID}),
		http.StatusNotFound, codeNotFound)
	s := alice.series(base(map[string]any{"category_id": alice.category("Abbonamenti", "").ID, "merchant": "Operatore telefonico"}))
	if s.MerchantID == nil {
		t.Fatal("merchant by name not set")
	}
	alice.wantProblem(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"category_id": alice.systemCategory("investment_fees").ID},
		http.StatusUnprocessableEntity, "category_not_assignable")
	alice.wantProblem(http.MethodPost, "/recurring", base(map[string]any{"merchant": strings.Repeat("a", 61)}),
		http.StatusUnprocessableEntity, codeValidationFailed)
}

// The fee of a transfer series can be changed when an occurrence is
// confirmed or posted by hand, like its date and amount.
func TestTransferSeriesFeeOverride(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	pension := alice.account("Fondo pensione", "investment", "pension", 0)
	s := alice.series(map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": pension.ID, "amount": 20000, "fee": 100,
		"start_date": "2026-10-30", "auto_post": false})
	if len(s.Pending) != 1 {
		t.Fatalf("pending %+v", s.Pending)
	}
	var o store.Occurrence
	alice.must(http.MethodPost, "/occurrences/"+*s.Pending[0].ID+"/confirm", map[string]any{"amount": 30000, "fee": 250}, http.StatusOK, &o)
	var tr store.Transfer
	alice.must(http.MethodGet, "/transfers/"+*o.TransferID, nil, http.StatusOK, &tr)
	if tr.Amount != 30000 || tr.Fee != 250 || len(tr.LegIDs) != 3 || tr.Date.String() != "2026-11-30" {
		t.Fatalf("confirmed: %+v", tr)
	}
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-30", "fee": 0}, http.StatusCreated, &o)
	alice.must(http.MethodGet, "/transfers/"+*o.TransferID, nil, http.StatusOK, &tr)
	if tr.Amount != 20000 || tr.Fee != 0 || len(tr.LegIDs) != 2 {
		t.Fatalf("posted by hand: %+v", tr)
	}
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-09-30", "fee": -1},
		http.StatusUnprocessableEntity, codeValidationFailed)
}

// Issue #139: what each active series takes in the next 12 months.
func TestRecurringCosts(t *testing.T) {
	ts := newTestServer(t) // today is 30 November 2026
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	inv := alice.account("Fondo pensione", "investment", "pension", 0)
	monthly := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -5800, "description": "Abbonamento treno", "start_date": "2026-12-01", "every_n": 1, "unit": "month"})
	bimonthly := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -7920, "description": "Bolletta luce", "start_date": "2026-12-10", "every_n": 2, "unit": "month"})
	yearly := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -45000, "description": "Assicurazione auto", "start_date": "2027-03-01", "every_n": 1, "unit": "year"})
	tr := alice.series(map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": inv.ID, "amount": 20000, "start_date": "2026-12-15", "every_n": 1, "unit": "month"})
	paused := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -999, "description": "Musica", "start_date": "2026-12-05", "every_n": 1, "unit": "month"})
	alice.must(http.MethodPatch, "/recurring/"+paused.ID, map[string]any{"active": false}, http.StatusOK, nil)
	var out struct {
		From, To string
		Items    []struct {
			SeriesID    string `json:"series_id"`
			Occurrences int    `json:"occurrences"`
			Total       int64  `json:"total"`
		}
	}
	alice.must(http.MethodGet, "/recurring/costs", nil, http.StatusOK, &out)
	got := map[string][2]int64{}
	for _, it := range out.Items {
		got[it.SeriesID] = [2]int64{int64(it.Occurrences), it.Total}
	}
	want := map[string][2]int64{monthly.ID: {12, -69600}, bimonthly.ID: {6, -47520}, yearly.ID: {1, -45000}, tr.ID: {12, 240000}}
	if len(got) != len(want) || out.From != "2026-11-30" || out.To != "2027-11-29" {
		t.Fatalf("got %+v from %s to %s", got, out.From, out.To)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %v, want %v", id, got[id], w)
		}
	}
}

// The window of the recurring costs is always a whole year, also from 29
// February, so a series due on the 28th counts 12 times (issue #149).
func TestRecurringCostsWindowIsAWholeYear(t *testing.T) {
	for _, c := range []struct{ today, to string }{
		{"2026-11-30", "2027-11-29"},
		{"2028-02-29", "2029-02-28"},
		{"2027-02-28", "2028-02-27"},
		{"2026-01-31", "2027-01-30"},
	} {
		if got := yearAfter(civil.MustParse(c.today)); got.String() != c.to {
			t.Errorf("%s: %s, want %s", c.today, got, c.to)
		}
	}
}

// A transfer series also says what its fee takes over the year, as a
// negative amount (issue #152).
func TestRecurringCostsIncludeTransferFees(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	deposit := alice.account("Conto deposito", "cash", "savings", 0)
	tr := alice.series(map[string]any{"kind": "transfer", "account_id": acc.ID, "to_account_id": deposit.ID, "amount": 20000, "fee": 150, "start_date": "2026-12-15", "every_n": 1, "unit": "month"})
	bill := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -7920, "description": "Bolletta luce", "start_date": "2026-12-10", "every_n": 1, "unit": "month"})
	var out struct {
		Items []struct {
			SeriesID string `json:"series_id"`
			Total    int64  `json:"total"`
			Fees     *int64 `json:"fees"`
		}
	}
	alice.must(http.MethodGet, "/recurring/costs", nil, http.StatusOK, &out)
	if len(out.Items) != 2 {
		t.Fatalf("items %+v", out.Items)
	}
	for _, it := range out.Items {
		switch {
		case it.SeriesID == tr.ID && (it.Total != 240000 || it.Fees == nil || *it.Fees != -1800):
			t.Errorf("transfer %+v", it)
		case it.SeriesID == bill.ID && (it.Fees == nil || *it.Fees != 0):
			t.Errorf("bill %+v", it)
		}
	}
}

// Issue #243: moving the end of a series that had finished posts nothing
// for the time it was over; moving the end of one still running loses
// nothing.
func TestLaterEndDateDoesNotBackfill(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1000, "start_date": "2026-11-30", "end_date": "2026-12-15"})
	alice = alice.tokenClient("read-write") // the session would expire meanwhile
	ts.clock.Advance(152 * 24 * time.Hour)  // 2027-05-01
	var out store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"end_date": nil}, http.StatusOK, &out)
	if p := alice.list("account=" + acc.ID); len(p.Items) != 1 {
		t.Fatalf("the new end posted the months gone by: %d items", len(p.Items))
	}
	if out.NextDue == nil || out.NextDue.String() != "2027-05-30" {
		t.Fatalf("next due %v", out.NextDue)
	}
	// Not over yet: the server was off since April's date, an edit of the
	// end still posts it.
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"end_date": "2027-12-31"}, http.StatusOK, nil)
	ts.clock.Advance(31 * 24 * time.Hour) // 2027-06-01
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"end_date": nil}, http.StatusOK, nil)
	if p := alice.list("account=" + acc.ID); len(p.Items) != 2 {
		t.Fatalf("a running series lost a date: %d items", len(p.Items))
	}
}

// Issue #244: a series that touches an archived account is stopped, and
// carries on from the day the account is opened again.
func TestArchivedAccountStopsItsSeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	risparmio := alice.account("Conto risparmio", "cash", "savings", 0)
	spesa := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "start_date": "2026-12-10"})
	giro := alice.series(map[string]any{"kind": "transfer", "account_id": conto.ID, "to_account_id": risparmio.ID, "amount": 5000, "start_date": "2026-12-12"})
	alice = alice.tokenClient("read-write") // the session would expire meanwhile
	next := func(id string) string {
		var s store.Series
		alice.must(http.MethodGet, "/recurring/"+id, nil, http.StatusOK, &s)
		if s.NextDue == nil {
			return ""
		}
		return s.NextDue.String()
	}
	costs := func() int {
		var out struct{ Items []seriesCost }
		alice.must(http.MethodGet, "/recurring/costs", nil, http.StatusOK, &out)
		return len(out.Items)
	}
	archive := func(id string, on bool) {
		alice.must(http.MethodPatch, "/accounts/"+id, map[string]any{"archived": on}, http.StatusOK, nil)
	}

	// The destination alone stops the transfer.
	archive(risparmio.ID, true)
	if next(giro.ID) != "" || next(spesa.ID) != "2026-12-10" || costs() != 1 {
		t.Fatalf("next %q and %q, %d costs", next(giro.ID), next(spesa.ID), costs())
	}
	archive(conto.ID, true)
	ts.clock.Advance(92 * 24 * time.Hour) // 2027-03-02
	if posted, pending := ts.runner().RunOnce(context.Background()); posted != 0 || pending != 0 {
		t.Fatalf("posted %d, pending %d on archived accounts", posted, pending)
	}
	// Changing the series meanwhile posts nothing either.
	alice.must(http.MethodPatch, "/recurring/"+spesa.ID, map[string]any{"amount": -1200}, http.StatusOK, nil)

	archive(conto.ID, false)
	if next(spesa.ID) != "2027-03-10" || next(giro.ID) != "" {
		t.Fatalf("next %q and %q", next(spesa.ID), next(giro.ID))
	}
	ts.clock.Advance(8 * 24 * time.Hour) // 2027-03-10
	if posted, _ := ts.runner().RunOnce(context.Background()); posted != 1 {
		t.Fatalf("posted %d after opening the account again", posted)
	}
	if p := alice.list(""); len(p.Items) != 1 || p.Items[0].Date.String() != "2027-03-10" {
		t.Fatalf("movements %+v", p.Items)
	}
}

// Moving a series from an archived account to an open one resumes it from
// that day.
func TestSeriesMovedOffAnArchivedAccount(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	vecchio := alice.account("Conto vecchio", "cash", "current", 0)
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": vecchio.ID, "amount": -1000, "start_date": "2026-12-10"})
	alice = alice.tokenClient("read-write")
	alice.must(http.MethodPatch, "/accounts/"+vecchio.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	ts.clock.Advance(92 * 24 * time.Hour) // 2027-03-02
	var out store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"account_id": conto.ID}, http.StatusOK, &out)
	if p := alice.list(""); len(p.Items) != 0 || out.NextDue == nil || out.NextDue.String() != "2027-03-10" {
		t.Fatalf("%d movements, next %v", len(p.Items), out.NextDue)
	}
}

// Issue #254: an occurrence says what it posted, whatever the series'
// amount is now; a split counts whole, a deleted movement nothing.
func TestOccurrenceAmountIsWhatItPosted(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	risparmio := alice.account("Conto risparmio", "cash", "savings", 0)
	spesa := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -3000, "start_date": "2026-11-30"})
	giro := alice.series(map[string]any{"kind": "transfer", "account_id": conto.ID, "to_account_id": risparmio.ID, "amount": 5000, "start_date": "2026-11-30"})
	attesa := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -700, "start_date": "2026-11-30", "auto_post": false})
	amount := func(id string) *int64 {
		t.Helper()
		return alice.occurrences(id, "from=2026-11-30&to=2026-11-30")[0].Amount
	}
	alice.must(http.MethodPatch, "/recurring/"+spesa.ID, map[string]any{"amount": -9900}, http.StatusOK, nil)
	if a := amount(spesa.ID); a == nil || *a != -3000 {
		t.Fatalf("posted %v", a)
	}
	if a := amount(giro.ID); a == nil || *a != 5000 {
		t.Fatalf("transfer %v", a)
	}
	if a := amount(attesa.ID); a != nil {
		t.Fatalf("pending %d", *a)
	}
	id := *alice.occurrences(spesa.ID, "from=2026-11-30&to=2026-11-30")[0].TransactionID
	var sp store.Split
	alice.must(http.MethodPost, "/splits", map[string]any{"account_id": conto.ID, "date": "2026-11-30", "replaces": id,
		"parts": []map[string]any{{"amount": -1000}, {"amount": -2000}}}, http.StatusCreated, &sp)
	if a := amount(spesa.ID); a == nil || *a != -3000 {
		t.Fatalf("split %v", a)
	}
	alice.must(http.MethodDelete, "/splits/"+sp.ID, nil, http.StatusNoContent, nil)
	if a := amount(spesa.ID); a != nil {
		t.Fatalf("deleted %d", *a)
	}
}
