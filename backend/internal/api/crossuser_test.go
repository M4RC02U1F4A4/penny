package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
)

// world is one user with one of every resource, and their ids by kind.
type world struct {
	c   *client
	ids map[string]string
}

// seedWorld gives c one of each resource through the API. Every task that
// adds a resource with its own routes adds it here.
func seedWorld(c *client) world {
	c.ts.t.Helper()
	w := world{c: c, ids: map[string]string{}}
	w.ids["account"] = c.account("Portafoglio titoli", "investment", "brokerage", 100000).ID
	var v struct{ ID string }
	c.must(http.MethodPost, "/accounts/"+w.ids["account"]+"/valuations", map[string]any{"date": "2026-11-27", "value": 120000}, http.StatusCreated, &v)
	w.ids["valuation"] = v.ID
	var tok struct{ ID string }
	c.must(http.MethodPost, "/tokens", map[string]any{"name": "script", "scope": "read"}, http.StatusCreated, &tok)
	w.ids["token"] = tok.ID
	c.ts.api.pushPublicKey = "key"
	var dev struct{ ID string }
	c.must(http.MethodPost, "/push/subscriptions", device("https://fcm.googleapis.com/fcm/send/"+c.user.Username), http.StatusCreated, &dev)
	w.ids["push"] = dev.ID
	w.ids["category"] = c.category("Cibo", "").ID
	w.ids["merchant"] = c.merchant("Supermercato").ID
	cash := c.account("Conto corrente", "cash", "current", 0).ID
	tr := c.transaction(map[string]any{"account_id": cash, "date": "2026-11-29", "amount": -6412, "owed": []map[string]any{{"person": "Carla", "amount": 1000}}})
	w.ids["transaction"], w.ids["owed"] = tr.ID, tr.Owed[0].ID
	w.ids["transfer"] = c.transfer(map[string]any{"from_account_id": cash, "to_account_id": w.ids["account"], "date": "2026-11-27", "amount": 40000, "fee": 295}).ID
	s := c.series(map[string]any{"kind": "transaction", "account_id": cash, "amount": -1199, "start_date": "2026-11-30", "auto_post": false})
	w.ids["series"] = s.ID
	w.ids["occurrence"] = *s.Pending[0].ID
	w.ids["budget"] = c.budget(monthlyBody(w.ids["category"], "2026-11-01", 40000)).ID
	w.ids["event"] = c.event(map[string]any{"name": "Trasloco", "amount": 200000}).ID
	w.ids["split"] = c.split(map[string]any{"account_id": cash, "date": "2026-11-28", "parts": []map[string]any{{"category_id": w.ids["category"], "amount": -100}, {"category_id": nil, "amount": -200}}}).ID
	var g, mv struct{ ID string }
	c.must(http.MethodPost, "/goals", map[string]any{"name": "Vacanza", "target": 400000, "kind": "pot", "account_id": cash}, http.StatusCreated, &g)
	c.must(http.MethodPost, "/goals/"+g.ID+"/moves", map[string]any{"date": "2026-11-30", "amount": 40000}, http.StatusCreated, &mv)
	w.ids["goal"], w.ids["goal_move"] = g.ID, mv.ID
	return w
}

// crossUserCases names, for each route with an {id}, the kind of resource
// the id is and a valid body, so that a 404 can only come from the owner
// check. Routes of the administrator are not data and are left out.
var crossUserCases = map[string]struct {
	kind string
	body any
}{
	"GET /accounts/{id}":               {"account", nil},
	"PATCH /accounts/{id}":             {"account", map[string]any{"name": "Preso"}},
	"DELETE /accounts/{id}":            {"account", nil},
	"GET /accounts/{id}/valuations":    {"account", nil},
	"POST /accounts/{id}/valuations":   {"account", map[string]any{"date": "2026-11-28", "value": 1}},
	"PATCH /valuations/{id}":           {"valuation", map[string]any{"value": 1}},
	"DELETE /valuations/{id}":          {"valuation", nil},
	"DELETE /tokens/{id}":              {"token", nil},
	"DELETE /push/subscriptions/{id}":  {"push", nil},
	"PATCH /categories/{id}":           {"category", map[string]any{"name": "Preso"}},
	"POST /categories/{id}/delete":     {"category", map[string]any{"move_to": nil}},
	"PATCH /merchants/{id}":            {"merchant", map[string]any{"name": "Preso"}},
	"DELETE /merchants/{id}":           {"merchant", nil},
	"POST /merchants/{id}/merge":       {"merchant", map[string]any{"into": "self"}},
	"GET /transactions/{id}":           {"transaction", nil},
	"PATCH /transactions/{id}":         {"transaction", map[string]any{"amount": -1}},
	"DELETE /transactions/{id}":        {"transaction", nil},
	"POST /owed/{id}/link":             {"owed", map[string]any{"transaction_id": "none"}},
	"POST /owed/{id}/forgive":          {"owed", nil},
	"GET /transfers/{id}":              {"transfer", nil},
	"PATCH /transfers/{id}":            {"transfer", map[string]any{"amount": 1}},
	"DELETE /transfers/{id}":           {"transfer", nil},
	"GET /recurring/{id}":              {"series", nil},
	"PATCH /recurring/{id}":            {"series", map[string]any{"amount": -1}},
	"DELETE /recurring/{id}":           {"series", nil},
	"GET /recurring/{id}/occurrences":  {"series", nil},
	"POST /recurring/{id}/occurrences": {"series", map[string]any{"due_date": "2026-12-30"}},
	"POST /occurrences/{id}/confirm":   {"occurrence", map[string]any{}},
	"POST /occurrences/{id}/skip":      {"occurrence", nil},
	"PATCH /budgets/{id}":              {"budget", map[string]any{"carry": false}},
	"DELETE /budgets/{id}":             {"budget", nil},
	"GET /budgets/{id}/history":        {"budget", nil},
	"GET /events/{id}":                 {"event", nil},
	"GET /splits/{id}":                 {"split", nil},
	"PATCH /splits/{id}":               {"split", map[string]any{"note": "x"}},
	"DELETE /splits/{id}":              {"split", nil},
	"PATCH /events/{id}":               {"event", map[string]any{"amount": 1}},
	"DELETE /events/{id}":              {"event", nil},
	"POST /events/{id}/transactions":   {"event", map[string]any{"ids": []string{"x"}}},
	"GET /goals/{id}":                  {"goal", nil},
	"PATCH /goals/{id}":                {"goal", map[string]any{"target": 1}},
	"DELETE /goals/{id}":               {"goal", nil},
	"GET /goals/{id}/moves":            {"goal", nil},
	"POST /goals/{id}/moves":           {"goal", map[string]any{"amount": 1}},
	"DELETE /goal-moves/{id}":          {"goal_move", nil},
}

var notData = map[string]bool{"PATCH /users/{id}": true, "DELETE /users/{id}": true}

// snapshot is everything a user owns, as text, to see that nothing changed.
func snapshot(t *testing.T, ts *testServer, userID string) string {
	t.Helper()
	var b strings.Builder
	for _, table := range []string{"accounts", "valuations", "api_tokens", "categories", "merchants", "transactions", "transfers", "series", "occurrences", "budgets", "events", "splits", "owed_shares", "goals", "goal_moves"} {
		rows, err := ts.store.DB().QueryContext(context.Background(), `SELECT * FROM `+table+` WHERE user_id = $1 ORDER BY id`, userID)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&b, table, vals)
		}
		rows.Close()
	}
	return b.String()
}

func TestEveryIDRouteHasCrossUserCase(t *testing.T) {
	var missing []string
	for _, r := range build(Options{}).routes {
		key := r.Method + " " + r.Pattern
		if strings.Contains(r.Pattern, "{id}") && !notData[key] {
			if _, ok := crossUserCases[key]; !ok {
				missing = append(missing, key)
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("routes without a cross-user case: %v", missing)
	}
}

// TestCrossUser calls every route with an id as alice, with bob's ids:
// each must be 404 and leave bob's data as it was.
func TestCrossUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	seedWorld(alice)
	bob := seedWorld(ts.register("bob"))
	before := snapshot(t, ts, bob.c.user.ID)

	keys := make([]string, 0, len(crossUserCases))
	for k := range crossUserCases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		cs := crossUserCases[key]
		method, pattern, _ := strings.Cut(key, " ")
		id, ok := bob.ids[cs.kind]
		if !ok {
			t.Fatalf("%s: no %s in the world", key, cs.kind)
		}
		path := strings.Replace(pattern, "{id}", id, 1)
		r := alice.do(method, path, cs.body)
		if r.status != http.StatusNotFound || r.problem().Code != codeNotFound {
			t.Errorf("%s with bob's id: %d %s", key, r.status, r.body)
		}
	}
	if after := snapshot(t, ts, bob.c.user.ID); after != before {
		t.Fatalf("bob's data changed:\nbefore %s\nafter %s", before, after)
	}
}
