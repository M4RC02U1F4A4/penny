package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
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

// Issue #214: a share let go just after midnight, in the installation's
// time zone (Europe/Rome by default), is let go on that day, not on the
// UTC one.
func TestOwedForgivenOnLocalDay(t *testing.T) {
	ts, alice, _, _, cena := owedWorld(t)
	ts.clock.Advance(13*time.Hour + 30*time.Minute) // 2026-11-30 23:30 UTC, 00:30 of 2026-12-01 in Rome
	var sh store.OwedShare
	alice.must(http.MethodPost, "/owed/"+cena.Owed[0].ID+"/forgive", nil, http.StatusOK, &sh)
	if sh.ForgivenOn == nil || sh.ForgivenOn.String() != "2026-12-01" {
		t.Fatalf("forgiven %+v", sh)
	}
}
