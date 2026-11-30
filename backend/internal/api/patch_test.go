package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// patchTogether sends the bodies to path all at once, each one PATCH, and
// fails unless every one is answered 200.
func (c *client) patchTogether(path string, bodies []map[string]any) {
	c.ts.t.Helper()
	statuses := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, b := range bodies {
		wg.Go(func() { statuses[i] = c.do(http.MethodPatch, path, b).status })
	}
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusOK {
			c.ts.t.Fatalf("PATCH %s %v: %d", path, bodies[i], s)
		}
	}
}

func (c *client) get(path string, out any) {
	c.ts.t.Helper()
	r := c.must(http.MethodGet, path, nil, http.StatusOK, nil)
	if err := json.Unmarshal(r.body, out); err != nil {
		c.ts.t.Fatal(err)
	}
}

// Issue #77: PATCHes of different fields of one row, sent together, all
// stick.
func TestConcurrentPatchesKeepEveryField(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read-write")
	current := alice.account("Conto corrente", "cash", "current", 0)
	cash := alice.account("Contanti", "cash", "cash", 0)
	for round := range 10 {
		acc := script.account("Conto "+string(rune('A'+round)), "cash", "savings", 0)
		script.patchTogether("/accounts/"+acc.ID, []map[string]any{
			{"color": "#16a34a"}, {"icon": "piggy-bank"}, {"sort_order": 7}, {"archived": true},
		})
		var gotAcc store.Account
		script.get("/accounts/"+acc.ID, &gotAcc)
		if gotAcc.Color != "#16a34a" || gotAcc.Icon != "piggy-bank" || gotAcc.SortOrder != 7 || !gotAcc.Archived {
			t.Fatalf("round %d: account %+v", round, gotAcc)
		}

		cat := script.category("Categoria "+string(rune('A'+round)), "")
		script.patchTogether("/categories/"+cat.ID, []map[string]any{{"color": "#16a34a"}, {"icon": "piggy-bank"}, {"sort_order": 7}})
		var cats struct{ Items []store.Category }
		script.get("/categories", &cats)
		for _, c := range cats.Items {
			if c.ID == cat.ID && (c.Color != "#16a34a" || c.Icon != "piggy-bank" || c.SortOrder != 7) {
				t.Fatalf("round %d: category %+v", round, c)
			}
		}

		tr := script.transfer(map[string]any{"from_account_id": current.ID, "to_account_id": cash.ID, "date": "2026-11-20", "amount": 1000})
		script.patchTogether("/transfers/"+tr.ID, []map[string]any{{"note": "Giroconto"}, {"amount": 2000}, {"date": "2026-11-21"}})
		var gotTr store.Transfer
		script.get("/transfers/"+tr.ID, &gotTr)
		if gotTr.Note != "Giroconto" || gotTr.Amount != 2000 || gotTr.Date.String() != "2026-11-21" {
			t.Fatalf("round %d: transfer %+v", round, gotTr)
		}

		sr := script.series(map[string]any{"kind": "transaction", "account_id": current.ID, "amount": -100, "start_date": "2027-01-01"})
		script.patchTogether("/recurring/"+sr.ID, []map[string]any{{"description": "Palestra"}, {"amount": -4000}, {"note": "mensile"}})
		var gotSr store.Series
		script.get("/recurring/"+sr.ID, &gotSr)
		if gotSr.Description != "Palestra" || gotSr.Amount != -4000 || gotSr.Note != "mensile" {
			t.Fatalf("round %d: series %+v", round, gotSr)
		}
	}
}
