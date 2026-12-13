package api

import (
	"net/http"
	"testing"
)

// Issue #215: a series given both merchant and merchant_id is refused
// like a transaction or a split, on creation and on edit.
func TestSeriesMerchantExclusive(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 0)
	s := alice.series(map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "description": "Palestra",
		"start_date": "2026-11-30", "merchant": "Palestra Centro"})
	if s.MerchantID == nil {
		t.Fatalf("series %+v", s)
	}
	both := map[string]any{"kind": "transaction", "account_id": conto.ID, "amount": -1000, "start_date": "2026-11-30",
		"merchant": "Supermercato", "merchant_id": *s.MerchantID}
	p := alice.wantProblem(http.MethodPost, "/recurring", both, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "merchant" || p.Errors[0].Code != "exclusive_with_merchant_id" {
		t.Fatalf("%+v", p.Errors)
	}
	p = alice.wantProblem(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"merchant": "Supermercato", "merchant_id": nil},
		http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "merchant" || p.Errors[0].Code != "exclusive_with_merchant_id" {
		t.Fatalf("%+v", p.Errors)
	}
	// One of the two is still fine, and a bad name is still invalid.
	alice.must(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"merchant": "Supermercato"}, http.StatusOK, nil)
	alice.wantProblem(http.MethodPatch, "/recurring/"+s.ID, map[string]any{"merchant": " "}, http.StatusUnprocessableEntity, codeValidationFailed)
}
