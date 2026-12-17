package api

import (
	"net/http"
	"testing"
)

type goalOut struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Due        *string  `json:"due"`
	AccountIDs []string `json:"account_ids"`
	Archived   bool     `json:"archived"`
	Saved      int64    `json:"saved"`
	Missing    int64    `json:"missing"`
	Needed     *int64   `json:"needed"`
	Status     string   `json:"status"`
}

// Savings goals (issue #237): a pot filled by hand inside Conto risparmio,
// and a goal that follows the same account, counting only its free part.
func TestGoals(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	risparmio := alice.account("Conto risparmio", "cash", "savings", 840000).ID
	deposito := alice.account("Conto deposito", "cash", "savings", 300000).ID
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0).ID

	var pot goalOut
	alice.must(http.MethodPost, "/goals", map[string]any{"name": "Vacanza", "target": 400000, "due": "2027-08-15", "kind": "pot", "account_id": risparmio},
		http.StatusCreated, &pot)
	if pot.Kind != "pot" || pot.Due == nil || *pot.Due != "2027-08-31" || pot.Saved != 0 || pot.Status != "behind" {
		t.Fatalf("pot %+v", pot)
	}
	alice.must(http.MethodPost, "/goals/"+pot.ID+"/moves", map[string]any{"amount": 120000}, http.StatusCreated, nil)
	// Taking out more than it holds is refused, before or after.
	alice.wantProblem(http.MethodPost, "/goals/"+pot.ID+"/moves", map[string]any{"amount": -130000}, http.StatusUnprocessableEntity, "more_than_saved")
	alice.wantProblem(http.MethodPost, "/goals/"+pot.ID+"/moves", map[string]any{"date": "2026-11-01", "amount": -1}, http.StatusUnprocessableEntity, "more_than_saved")
	alice.wantProblem(http.MethodPost, "/goals/"+pot.ID+"/moves", map[string]any{"amount": 0}, http.StatusUnprocessableEntity, "validation_failed")

	var follow goalOut
	alice.must(http.MethodPost, "/goals", map[string]any{"name": "Fondo emergenze", "target": 600000, "kind": "accounts", "account_ids": []string{risparmio}},
		http.StatusCreated, &follow)
	// 8.400 € in the account, 1.200 in its pot: 7.200 free, enough.
	if follow.Saved != 720000 || follow.Status != "reached" || follow.Missing != 0 || follow.Needed != nil {
		t.Fatalf("follow %+v", follow)
	}
	// One goal per account; another account is fine.
	alice.wantProblem(http.MethodPost, "/goals", map[string]any{"name": "Auto", "target": 1, "kind": "accounts", "account_ids": []string{risparmio, deposito}},
		http.StatusConflict, "account_taken")
	alice.must(http.MethodPost, "/goals", map[string]any{"name": "Auto", "target": 1200000, "kind": "accounts", "account_ids": []string{deposito, deposito}},
		http.StatusCreated, nil)
	// A pot only lives in a cash account.
	alice.wantProblem(http.MethodPost, "/goals", map[string]any{"name": "X", "target": 1, "kind": "pot", "account_id": broker}, http.StatusUnprocessableEntity, "pot_not_cash")
	// Kind and account do not change.
	alice.wantProblem(http.MethodPatch, "/goals/"+pot.ID, map[string]any{"kind": "accounts"}, http.StatusUnprocessableEntity, "validation_failed")
	alice.wantProblem(http.MethodPatch, "/goals/"+pot.ID, map[string]any{"account_id": deposito}, http.StatusUnprocessableEntity, "validation_failed")
	// An account goals use cannot be deleted.
	alice.wantProblem(http.MethodDelete, "/accounts/"+deposito, nil, http.StatusConflict, "account_in_use")

	// The account's page lists its pots; archived goals leave the list.
	var list struct{ Items []goalOut }
	alice.must(http.MethodGet, "/goals?account="+risparmio, nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ID != pot.ID || list.Items[0].Saved != 120000 {
		t.Fatalf("pots %+v", list.Items)
	}
	alice.must(http.MethodPatch, "/goals/"+pot.ID, map[string]any{"archived": true}, http.StatusOK, nil)
	alice.must(http.MethodGet, "/goals", nil, http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Fatalf("goals %+v", list.Items)
	}
	// The archived pot holds nothing aside: the whole balance is free.
	alice.must(http.MethodGet, "/goals/"+follow.ID, nil, http.StatusOK, &follow)
	if follow.Saved != 840000 {
		t.Fatalf("follow after archive %+v", follow)
	}
	var moves struct{ Items []struct{ ID string } }
	alice.must(http.MethodGet, "/goals/"+pot.ID+"/moves", nil, http.StatusOK, &moves)
	if len(moves.Items) != 1 {
		t.Fatalf("moves %+v", moves)
	}
	alice.wantProblem(http.MethodGet, "/goals/"+follow.ID+"/moves", nil, http.StatusConflict, "not_a_pot")
	alice.must(http.MethodDelete, "/goal-moves/"+moves.Items[0].ID, nil, http.StatusNoContent, nil)
	alice.must(http.MethodDelete, "/goals/"+pot.ID, nil, http.StatusNoContent, nil)
	alice.wantProblem(http.MethodGet, "/goals/"+pot.ID, nil, http.StatusNotFound, codeNotFound)
}
