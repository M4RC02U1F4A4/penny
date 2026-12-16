package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// goTo moves the test clock forward to 10:00 UTC of day.
func (ts *testServer) goTo(day string) {
	ts.t.Helper()
	to, err := time.Parse(time.DateOnly, day)
	if err != nil {
		ts.t.Fatal(err)
	}
	d := to.Add(10 * time.Hour).Sub(ts.clock.Now())
	if d < 0 {
		ts.t.Fatalf("the clock is already past %s", day)
	}
	ts.clock.Advance(d)
}

func (ts *testServer) run() (posted, pending int) {
	ts.t.Helper()
	return ts.runner().RunOnce(ts.t.Context())
}

func dated(p store.TransactionPage) []string {
	out := []string{}
	for _, tx := range p.Items {
		out = append(out, tx.Date.String())
	}
	return out
}

// Issue #231: 2 January 2027 is a Saturday. next_monday posts it on the 4th,
// previous_friday on the 1st; February's due date is a Tuesday and stays.
func TestWeekendShiftPostsOnShiftedDay(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	risparmi := alice.account("Conto risparmio", "cash", "savings", 0)
	rata := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra",
		"start_date": "2027-01-02", "weekend_shift": "next_monday"})
	if rata.WeekendShift != store.ShiftNextMonday || rata.NextDue == nil || rata.NextDue.String() != "2027-01-04" {
		t.Fatalf("shift %q, next due %v", rata.WeekendShift, rata.NextDue)
	}
	piano := alice.series(map[string]any{"kind": "transfer", "account_id": conto.ID, "to_account_id": risparmi.ID, "amount": 20000,
		"start_date": "2027-01-02", "weekend_shift": "previous_friday"})
	if piano.NextDue == nil || piano.NextDue.String() != "2027-01-01" {
		t.Fatalf("next due %v", piano.NextDue)
	}
	alice = alice.tokenClient("read-write")

	ts.goTo("2027-01-01")
	if posted, _ := ts.run(); posted != 1 {
		t.Fatalf("posted %d on Friday", posted)
	}
	if got := dated(alice.list("account=" + risparmi.ID)); len(got) != 1 || got[0] != "2027-01-01" {
		t.Fatalf("transfer on %v", got)
	}
	ts.goTo("2027-01-02")
	if posted, _ := ts.run(); posted != 0 {
		t.Fatalf("posted %d on Saturday", posted)
	}
	ts.goTo("2027-01-04")
	if posted, _ := ts.run(); posted != 1 {
		t.Fatalf("posted %d on Monday", posted)
	}
	if got := dated(alice.list("account=" + conto.ID + "&kind=expense")); len(got) != 1 || got[0] != "2027-01-04" {
		t.Fatalf("expense on %v", got)
	}
	os := alice.occurrences(rata.ID, "from=2027-01-01&to=2027-02-28")
	if len(os) != 2 || os[0].DueDate.String() != "2027-01-02" || os[0].Date.String() != "2027-01-04" || os[0].State != store.OccurrencePosted ||
		os[1].DueDate.String() != "2027-02-02" || os[1].Date.String() != "2027-02-02" || os[1].State != store.OccurrenceUpcoming {
		t.Fatalf("%+v", os)
	}
	var s store.Series
	alice.must(http.MethodGet, "/recurring/"+rata.ID, nil, http.StatusOK, &s)
	if s.NextDue == nil || s.NextDue.String() != "2027-02-02" {
		t.Fatalf("next due %v", s.NextDue)
	}
}

// Issue #231: occurrences are identified by their nominal date, so a new
// rule never brings back a due date already posted, skipped or pending.
func TestWeekendShiftChangeDoesNotPostTwice(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	mk := func(desc, shift string, auto bool) store.Series {
		return alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": desc,
			"start_date": "2027-01-02", "weekend_shift": shift, "auto_post": auto})
	}
	posted := mk("Registrata", "none", true)
	waiting := mk("Da confermare", "none", false)
	skipped := mk("Saltata", "none", false)
	friday := mk("Anticipata", "previous_friday", true)
	alice = alice.tokenClient("read-write")

	ts.goTo("2027-01-01")
	ts.run() // friday posts on the 1st
	ts.goTo("2027-01-02")
	if p, q := ts.run(); p != 1 || q != 2 {
		t.Fatalf("posted %d, pending %d on Saturday", p, q)
	}
	var sk store.Series
	alice.must(http.MethodGet, "/recurring/"+skipped.ID, nil, http.StatusOK, &sk)
	alice.must(http.MethodPost, "/occurrences/"+*sk.Pending[0].ID+"/skip", nil, http.StatusOK, nil)

	ts.goTo("2027-01-03")
	for _, s := range []store.Series{posted, waiting, skipped, friday} {
		alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"weekend_shift": "next_monday"}, http.StatusOK, nil)
	}
	ts.goTo("2027-01-04")
	if p, q := ts.run(); p != 0 || q != 0 {
		t.Fatalf("posted %d, pending %d on Monday after the change", p, q)
	}
	if got := dated(alice.list("account=" + conto.ID)); len(got) != 2 || got[0] != "2027-01-02" || got[1] != "2027-01-01" {
		t.Fatalf("movements on %v", got)
	}
	var w store.Series
	alice.must(http.MethodGet, "/recurring/"+waiting.ID, nil, http.StatusOK, &w)
	if len(w.Pending) != 1 || w.Pending[0].DueDate.String() != "2027-01-02" || w.Pending[0].Date.String() != "2027-01-04" {
		t.Fatalf("pending %+v", w.Pending)
	}
	if w.NextDue == nil || w.NextDue.String() != "2027-02-02" {
		t.Fatalf("next due %v", w.NextDue)
	}
	// One occurrence each; a posted one is dated by its movement, the
	// others by the new rule.
	for _, c := range []struct {
		s   store.Series
		day string
	}{{posted, "2027-01-02"}, {waiting, "2027-01-04"}, {skipped, "2027-01-04"}, {friday, "2027-01-01"}} {
		s, day := c.s, c.day
		if os := alice.occurrences(s.ID, "from=2026-12-28&to=2027-01-31"); len(os) != 1 || os[0].DueDate.String() != "2027-01-02" || os[0].Date.String() != day {
			t.Fatalf("%s: %+v", s.Description, os)
		}
	}
	if n := ts.count(`SELECT COUNT(*) FROM occurrences`); n != 4 {
		t.Fatalf("%d occurrences", n)
	}
}

// A due date not handled yet when the rule changes posts on its new day,
// once: the change is not a reschedule (posts_from stays).
func TestWeekendShiftChangePostsWhatIsNotHandledYet(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra",
		"start_date": "2027-01-02", "weekend_shift": "next_monday"})
	alice = alice.tokenClient("read-write")
	ts.goTo("2027-01-03")
	ts.run()
	var changed store.Series
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"weekend_shift": "previous_friday"}, http.StatusOK, &changed)
	if changed.PostsFrom != nil {
		t.Fatalf("posts_from %v", changed.PostsFrom)
	}
	if got := dated(alice.list("account=" + conto.ID)); len(got) != 1 || got[0] != "2027-01-01" {
		t.Fatalf("movements on %v", got)
	}
	ts.goTo("2027-01-04")
	if p, _ := ts.run(); p != 0 {
		t.Fatalf("posted %d", p)
	}
}

// A due date before the series existed is posted by hand by its nominal
// date, on the day it shifts to; the shifted day is not a due date.
func TestWeekendShiftPostByHand(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	// 31 October 2026 is a Saturday; the series is created on Monday 30
	// November, its due date that day.
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra",
		"start_date": "2026-10-31", "weekend_shift": "next_monday"})
	os := alice.occurrences(s.ID, "from=2026-11-01&to=2026-11-30")
	if len(os) != 2 || os[0].DueDate.String() != "2026-10-31" || os[0].Date.String() != "2026-11-02" || os[0].State != store.OccurrenceNone {
		t.Fatalf("%+v", os)
	}
	alice.wantProblem(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-11-02"}, http.StatusUnprocessableEntity, "not_a_due_date")
	var o store.Occurrence
	alice.must(http.MethodPost, "/recurring/"+s.ID+"/occurrences", map[string]any{"due_date": "2026-10-31"}, http.StatusCreated, &o)
	if o.DueDate.String() != "2026-10-31" || o.Date.String() != "2026-11-02" || o.State != store.OccurrencePosted {
		t.Fatalf("%+v", o)
	}
	if got := dated(alice.list("account=" + conto.ID)); len(got) != 2 || got[1] != "2026-11-02" {
		t.Fatalf("movements on %v", got)
	}
	// Saturday 5 December posts on Friday the 4th, still after today.
	f := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Corso",
		"start_date": "2026-12-05", "unit": "week", "weekend_shift": "previous_friday"})
	alice.wantProblem(http.MethodPost, "/recurring/"+f.ID+"/occurrences", map[string]any{"due_date": "2026-12-05"}, http.StatusUnprocessableEntity, "due_date_in_future")
}

func TestWeekendShiftValidation(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	body := func(unit, shift string) map[string]any {
		return map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "start_date": "2027-01-02", "unit": unit, "weekend_shift": shift}
	}
	fieldCode := func(p Problem) string {
		if len(p.Errors) != 1 || p.Errors[0].Field != "weekend_shift" {
			t.Fatalf("%+v", p.Errors)
		}
		return p.Errors[0].Code
	}
	if c := fieldCode(alice.wantProblem(http.MethodPost, "/recurring", body("day", "next_monday"), http.StatusUnprocessableEntity, codeValidationFailed)); c != "not_with_day_unit" {
		t.Fatalf("daily: %s", c)
	}
	if c := fieldCode(alice.wantProblem(http.MethodPost, "/recurring", body("month", "friday"), http.StatusUnprocessableEntity, codeValidationFailed)); c != "invalid" {
		t.Fatalf("unknown: %s", c)
	}
	s := alice.series(body("month", "next_monday"))
	if c := fieldCode(alice.wantProblem(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"unit": "day"}, http.StatusUnprocessableEntity, codeValidationFailed)); c != "not_with_day_unit" {
		t.Fatalf("to daily: %s", c)
	}
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"unit": "day", "weekend_shift": "none"}, http.StatusOK, nil)
	if d := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "start_date": "2027-01-02"}); d.WeekendShift != store.ShiftNone {
		t.Fatalf("default %q", d.WeekendShift)
	}
}

// A shift that crosses a month moves the due date into the other month's
// budget and occurrences: 31 January 2027 is a Sunday.
func TestWeekendShiftCrossesMonthInBudgets(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	abb := alice.category("Abbonamenti", "")
	mk := func(desc, shift string) store.Series {
		return alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": desc,
			"start_date": "2027-01-31", "category_id": abb.ID, "weekend_shift": shift})
	}
	mk("Anticipata", "previous_friday")
	after := mk("Posticipata", "next_monday")
	alice.budget(monthlyBody(abb.ID, "2026-11-01", 6000))
	script := alice.tokenClient("read")
	ts.goTo("2027-01-27")
	jan := script.budgetReport("2027-01")
	if len(jan) != 1 || len(jan[0].Due) != 1 || jan[0].Due[0].Description != "Anticipata" || jan[0].Due[0].Date.String() != "2027-01-29" {
		t.Fatalf("January %+v", jan)
	}
	if os := script.occurrences(after.ID, "from=2027-01-01&to=2027-01-31"); len(os) != 0 {
		t.Fatalf("January %+v", os)
	}
	// 28 February is a Sunday too: February's due date goes to March.
	if os := script.occurrences(after.ID, "from=2027-02-01&to=2027-02-28"); len(os) != 1 || os[0].DueDate.String() != "2027-01-31" || os[0].Date.String() != "2027-02-01" {
		t.Fatalf("February %+v", os)
	}
}

// Issue #231: a document from before the weekend shift imports with none;
// a shift goes out with the export and comes back with the import.
func TestWeekendShiftExportImport(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPost, "/import", demoDoc(t), http.StatusOK, nil)
	var list struct{ Items []store.Series }
	alice.must(http.MethodGet, "/recurring", nil, http.StatusOK, &list)
	var monthly *store.Series
	for i, s := range list.Items {
		if s.WeekendShift != store.ShiftNone {
			t.Fatalf("%s imported with %q", s.Description, s.WeekendShift)
		}
		if s.Unit != "day" && monthly == nil {
			monthly = &list.Items[i]
		}
	}
	if monthly == nil {
		t.Fatal("the demo has no series but daily ones")
	}
	alice.must(http.MethodPatch, "/recurring/"+monthly.ID, map[string]any{"weekend_shift": "next_monday"}, http.StatusOK, nil)
	doc := exportOf(t, alice)
	shifted := 0
	for _, s := range doc.Series {
		if s.WeekendShift == store.ShiftNextMonday {
			shifted++
		} else if s.WeekendShift != "" {
			t.Fatalf("exported %q", s.WeekendShift)
		}
	}
	if shifted != 1 {
		t.Fatalf("%d shifted series exported", shifted)
	}

	bob := ts.register("bob")
	b, _ := json.Marshal(doc)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", 1
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	bob.must(http.MethodGet, "/recurring", nil, http.StatusOK, &list)
	shifted = 0
	for _, s := range list.Items {
		if s.WeekendShift == store.ShiftNextMonday {
			shifted++
		}
	}
	if shifted != 1 {
		t.Fatalf("%d shifted series imported", shifted)
	}

	carol := ts.register("carol")
	bad := demoDoc(t)
	bad["series"].([]any)[0].(map[string]any)["weekend_shift"] = "friday"
	p := carol.wantProblem(http.MethodPost, "/import", bad, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "series[0].weekend_shift" || p.Errors[0].Code != "invalid" {
		t.Fatalf("%+v", p.Errors)
	}
}
