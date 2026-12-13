package api

import (
	"net/http"
	"testing"
)

// The from and to of the reports and of a series' occurrences: what each
// route answers (issue #215 shares their parsing).
func TestDateRanges(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra", "start_date": "2026-11-30"})
	occ := "/recurring/" + s.ID + "/occurrences"

	wantField := func(path, field, code string) {
		t.Helper()
		p := alice.wantProblem(http.MethodGet, path, nil, http.StatusUnprocessableEntity, codeValidationFailed)
		if len(p.Errors) != 1 || p.Errors[0].Field != field || p.Errors[0].Code != code {
			t.Fatalf("%s: %+v", path, p.Errors)
		}
	}
	// Reports: ordered, at most 18300 days.
	alice.must(http.MethodGet, "/reports/summary?from=2000-01-01&to=2050-02-07", nil, http.StatusOK, nil)
	wantField("/reports/summary?from=2000-01-01&to=2050-02-08", "to", "range_too_long")
	wantField("/reports/summary?from=2026-11-30&to=2026-11-01", "to", "before_from")
	p := alice.wantProblem(http.MethodGet, "/reports/summary?from=x&to=y", nil, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 2 || p.Errors[0].Field != "from" || p.Errors[1].Field != "to" {
		t.Fatalf("%+v", p.Errors)
	}
	// Occurrences: a to before from is not refused, at most 3660 days.
	alice.must(http.MethodGet, occ+"?from=2026-11-30&to=2026-11-01", nil, http.StatusOK, nil)
	alice.must(http.MethodGet, occ+"?from=2026-01-01&to=2036-01-09", nil, http.StatusOK, nil)
	wantField(occ+"?from=2026-01-01&to=2036-01-10", "to", "range_too_long")
	wantField(occ+"?from=x", "from", "invalid")
}
