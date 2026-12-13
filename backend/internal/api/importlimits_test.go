package api

import (
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Issue #209: an import stops at the first list past its limit, with the
// same answer as before, without building the rest of the list.
func TestImportTooManyRowsIsRefusedEarly(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")

	const rows = 1_000_000 // 3 MB of body; built whole, over 100 MB of accounts
	body := `{"format":"penny","version":1,"accounts":` + emptyObjects(rows) + `}`
	var p Problem
	got := allocated(func() {
		p = alice.wantProblem(http.MethodPost, "/import", body, http.StatusUnprocessableEntity, codeValidationFailed)
	})
	wantOnly(t, p, "accounts", "too_many")
	t.Logf("refusing %d accounts allocated %d KiB", rows, got>>10)
	if got > 32<<20 {
		t.Fatalf("refusing %d accounts allocated %d MiB", rows, got>>20)
	}

	// One past the limit, wherever the list is in the document.
	body = `{"merchants":` + emptyObjects(limits.Merchants+1) + `,"format":"penny","version":1}`
	p = alice.wantProblem(http.MethodPost, "/import", body, http.StatusUnprocessableEntity, codeValidationFailed)
	wantOnly(t, p, "merchants", "too_many")
	if n := ts.count(`SELECT COUNT(*) FROM merchants`); n != 0 {
		t.Fatalf("%d merchants written", n)
	}
}

// Issue #209: the import's other refusals keep their answers.
func TestImportRefusalsKeepTheirAnswers(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	for _, c := range []struct {
		body   string
		status int
		code   string
	}{
		{`[]`, http.StatusBadRequest, codeInvalidRequest},
		{`nonsense`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":1} {}`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":1,"colour":"blu"}`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":1,"accounts":[{"colour":"blu"}]}`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":1,"accounts":5}`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":1,"accounts":[`, http.StatusBadRequest, codeInvalidRequest},
		{`{"format":"penny","version":2}`, http.StatusUnprocessableEntity, "export_version_unsupported"},
		{`{"format":"cent","version":1}`, http.StatusUnprocessableEntity, "export_version_unsupported"},
		{`{"accounts":[]}`, http.StatusUnprocessableEntity, "export_version_unsupported"},
		{`{"version":2,"accounts":` + emptyObjects(limits.Accounts+1) + `}`, http.StatusUnprocessableEntity, "export_version_unsupported"},
	} {
		alice.wantProblem(http.MethodPost, "/import", c.body, c.status, c.code)
	}
	// A budget's amounts and a split's parts past their limits are refused
	// at the budget and the split, as Validate does.
	for _, c := range []struct{ body, field string }{
		{`{"format":"penny","version":1,"budgets":[{},{"amounts":` + emptyObjects(limits.BudgetAmounts+1) + `}]}`, "budgets[1].amounts"},
		{`{"format":"penny","version":1,"splits":[{"parts":` + emptyObjects(limits.SplitParts+1) + `}]}`, "splits[0].parts"},
	} {
		p := alice.wantProblem(http.MethodPost, "/import", c.body, http.StatusUnprocessableEntity, codeValidationFailed)
		found := false
		for _, f := range p.Errors {
			found = found || (f.Field == c.field && f.Code == "invalid")
		}
		if !found {
			t.Fatalf("%s: errors %+v", c.field, p.Errors)
		}
	}
}
