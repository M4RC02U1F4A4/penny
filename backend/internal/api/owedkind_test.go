package api

import (
	"net/http"
	"testing"
)

// Issue #214: shares sit only on an expense that counts, so never on an
// investment account, and a refund does not move to one.
func TestOwedOnlyOnCashAccounts(t *testing.T) {
	_, alice, conto, cats, cena := owedWorld(t)
	titoli := alice.account("Conto titoli", "investment", "brokerage", 0)
	alice.wantProblem(http.MethodPost, "/transactions", map[string]any{"account_id": titoli.ID, "date": "2026-11-20", "amount": -5000,
		"owed": []map[string]any{{"person": "Carla", "amount": 1000}}}, http.StatusUnprocessableEntity, "owed_not_expense")
	alice.wantProblem(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"account_id": titoli.ID},
		http.StatusUnprocessableEntity, "owed_not_expense")

	in := alice.transaction(map[string]any{"account_id": conto.ID, "date": "2026-11-25", "amount": 4000, "description": "Bonifico da Carla"})
	alice.must(http.MethodPost, "/owed/"+cena.Owed[0].ID+"/link", map[string]any{"transaction_id": in.ID}, http.StatusOK, nil)
	alice.wantProblem(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"account_id": titoli.ID},
		http.StatusConflict, "owed_refund_read_only")
	if r := alice.tx(in.ID); *r.AccountID != conto.ID || *r.CategoryID != cats["ristoranti"] {
		t.Fatalf("refund %+v", r)
	}
	// Another cash account is fine.
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	alice.must(http.MethodPatch, "/transactions/"+in.ID, map[string]any{"account_id": carta.ID}, http.StatusOK, nil)
	alice.must(http.MethodPatch, "/transactions/"+cena.ID, map[string]any{"account_id": carta.ID}, http.StatusOK, nil)
}
