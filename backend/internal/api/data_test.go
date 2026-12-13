package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func demoDoc(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile("../../testdata/demo-export.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func exportOf(t *testing.T, c *client) exportdoc.Document {
	t.Helper()
	var doc exportdoc.Document
	r := c.must(http.MethodGet, "/export", nil, http.StatusOK, &doc)
	if r.header.Get("Content-Disposition") != `attachment; filename="penny-export-2026-11-30.json"` {
		t.Fatalf("%v", r.header)
	}
	doc.ExportedAt = ""
	return doc
}

func TestRoundTrip(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPost, "/import", demoDoc(t), http.StatusOK, nil)
	first := exportOf(t, alice)

	bob := ts.register("bob")
	alice.must(http.MethodPatch, "/me", map[string]any{"display_name": "Alice"}, http.StatusOK, nil)
	b, _ := json.Marshal(first)
	var asMap map[string]any
	_ = json.Unmarshal(b, &asMap)
	asMap["format"], asMap["version"] = "penny", 1
	bob.must(http.MethodPost, "/import", asMap, http.StatusOK, nil)
	second := exportOf(t, bob)

	x, _ := json.Marshal(first)
	y, _ := json.Marshal(second)
	if string(x) != string(y) {
		t.Fatalf("round trip differs:\n%s\n%s", x[:400], y[:400])
	}

	// The demo user has what the overview needs.
	var sum struct{ Summary report.Summary }
	bob.must(http.MethodGet, "/reports/summary", nil, http.StatusOK, &sum)
	if sum.Summary.Income == 0 || sum.Summary.Invested == 0 {
		t.Fatalf("%+v", sum.Summary)
	}
	if p := bob.list("needs_review=true"); p.Totals.Count != 1 {
		t.Fatalf("to review %d", p.Totals.Count)
	}
	// The runner finds nothing more to post up to today.
	if posted, pending := ts.runner().RunOnce(t.Context()); posted != 0 || pending != 0 {
		t.Fatalf("posted %d pending %d", posted, pending)
	}
}

// A document exported before issue #15: Commissioni is a system category
// (fees) holding a transfer fee, Spese di gestione is at the top. The fee
// keeps its category, which comes in as an ordinary one.
func TestImportOlderSystemCategories(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	cats := doc["categories"].([]any)
	for _, c := range cats {
		if c.(map[string]any)["key"] == "gestione" {
			c.(map[string]any)["parent_key"] = nil
		}
	}
	doc["categories"] = append(cats, map[string]any{"key": "commissioni", "name": "Commissioni", "color": "#c026d3", "icon": "receipt", "system_key": "fees", "sort_order": 1000})
	doc["transfers"] = append(doc["transfers"].([]any), map[string]any{"key": "giroconto-vecchio", "from_account_key": "corrente", "to_account_key": "contanti",
		"date": "2026-11-02", "amount": 5000, "fee": 150, "fee_category_key": "commissioni"})
	alice.must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	var list struct{ Items []store.Category }
	alice.must(http.MethodGet, "/categories", nil, http.StatusOK, &list)
	var commissioni *store.Category
	for i, c := range list.Items {
		if c.Name == "Commissioni" {
			commissioni = &list.Items[i]
		}
	}
	if commissioni == nil || commissioni.SystemKey != nil || commissioni.TransactionCount != 1 {
		t.Fatalf("Commissioni: %+v", commissioni)
	}
	if fees := alice.systemCategory("investment_fees"); fees.ParentID == nil || *fees.ParentID != alice.systemCategory("investments").ID {
		t.Fatalf("Spese di gestione: %+v", fees)
	}
}

// Issue #33: an ordinary category with the name of a system one comes in
// renamed.
func TestImportOrdinaryCategoryNamedLikeSystem(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	doc["categories"] = append(doc["categories"].([]any),
		map[string]any{"key": "investimenti-vecchia", "name": "Investimenti", "color": "#0d9488", "icon": "trending-up"},
		map[string]any{"key": "gestione-vecchia", "name": "spese di gestione", "color": "#b45309", "icon": "settings"})
	doc["transactions"].([]any)[0].(map[string]any)["category_key"] = "investimenti-vecchia"
	alice.must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	var list struct{ Items []store.Category }
	alice.must(http.MethodGet, "/categories", nil, http.StatusOK, &list)
	got := map[string]*string{}
	for _, c := range list.Items {
		got[c.Name] = c.SystemKey
	}
	for _, name := range []string{"Investimenti (importata)", "spese di gestione (importata)"} {
		if k, ok := got[name]; !ok || k != nil {
			t.Fatalf("%s missing or system: %v", name, got)
		}
	}
	if k := got["Investimenti"]; k == nil || *k != "investments" {
		t.Fatalf("system Investimenti: %v", got)
	}
}

// Issue #68: imported series are checked like the ones POST /recurring
// creates.
func TestImportChecksSeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cases := map[string]struct {
		change map[string]any
		code   string
	}{
		"system category": {map[string]any{"category_key": "gestione"}, "category_not_assignable"},
		"same account":    {map[string]any{"kind": "transfer", "to_account_key": "corrente", "category_key": nil, "merchant_key": nil, "amount": 10000}, "transfer_same_account"},
	}
	for name, c := range cases {
		doc := demoDoc(t)
		sr := doc["series"].([]any)[0].(map[string]any)
		if sr["account_key"] != "corrente" {
			t.Fatalf("the demo's first series moved: %v", sr)
		}
		for k, v := range c.change {
			sr[k] = v
		}
		p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
		if len(p.Errors) != 1 || p.Errors[0].Field != "series[0]" || p.Errors[0].Code != c.code {
			t.Fatalf("%s: %+v", name, p.Errors)
		}
	}
	if n := ts.count(`SELECT COUNT(*) FROM series`); n != 0 {
		t.Fatalf("%d series stored", n)
	}
}

// The import stores parents before children whatever the document's order;
// an error still names the category by its index in the document.
func TestImportCategoryErrorAtDocumentIndex(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	cats := doc["categories"].([]any)
	// The demo's fifth category (index 4) is a child; a top category with
	// the name of the first one, added at the end, comes before it once
	// sorted.
	if cats[4].(map[string]any)["parent_key"] == nil {
		t.Fatalf("the demo's fifth category moved: %v", cats[4])
	}
	first := cats[0].(map[string]any)
	doc["categories"] = append(cats, map[string]any{"key": "doppia", "name": first["name"], "color": "#16a34a", "icon": "shirt"})
	p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
	want := fmt.Sprintf("categories[%d]", len(cats))
	if len(p.Errors) != 1 || p.Errors[0].Field != want || p.Errors[0].Code != "name_taken" || p.Errors[0].Detail == "" {
		t.Fatalf("want %s name_taken: %+v", want, p.Errors)
	}
}

// Issue #78: one import at a time on the whole server.
func TestOneImportAtATime(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	ts.api.importing <- struct{}{} // an import of alice's is running
	bob.wantProblem(http.MethodPost, "/import", demoDoc(t), http.StatusConflict, "import_in_progress")
	<-ts.api.importing
	bob.must(http.MethodPost, "/import", demoDoc(t), http.StatusOK, nil)
	alice.must(http.MethodPost, "/import", demoDoc(t), http.StatusOK, nil)
}

func TestImportIntoNonEmptyUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.merchant("Supermercato")
	alice.wantProblem(http.MethodPost, "/import", demoDoc(t), http.StatusConflict, "user_not_empty")
}

// A user who has only an event is not empty either (issue #146).
func TestImportIntoUserWithOnlyAnEvent(t *testing.T) {
	ts := newTestServer(t)
	bob := ts.register("bob")
	bob.event(map[string]any{"name": "Vacanza al mare", "amount": 150000})
	bob.wantProblem(http.MethodPost, "/import", demoDoc(t), http.StatusConflict, "user_not_empty")
}

func TestImportUnknownVersion(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	doc["version"] = 2
	alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, "export_version_unsupported")
}

func TestImportDanglingKey(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	doc["transactions"].([]any)[3].(map[string]any)["category_key"] = "missing"
	p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "transactions[3].category_key" {
		t.Fatalf("%+v", p.Errors)
	}
	if n := ts.count(`SELECT COUNT(*) FROM accounts`); n != 0 {
		t.Fatalf("%d accounts written", n)
	}
}

func TestImportIsAtomic(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	// Two merchants with the same name pass the document's own checks but
	// not the database: nothing may stay.
	ms := doc["merchants"].([]any)
	ms[1].(map[string]any)["name"] = ms[0].(map[string]any)["name"]
	p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
	if p.Errors[0].Code != "name_taken" {
		t.Fatalf("%+v", p.Errors)
	}
	if n := ts.count(`SELECT COUNT(*) FROM accounts`) + ts.count(`SELECT COUNT(*) FROM categories WHERE system_key IS NULL`); n != 0 {
		t.Fatalf("%d rows written", n)
	}
}

// A repeating budget has no end: an import that gives it one is refused,
// since every later PATCH of it would fail (issue #151).
func TestImportRefusesEndOnARepeatingBudget(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	doc := demoDoc(t)
	doc["budgets"] = []any{map[string]any{"category_key": "spesa", "period": "month", "start": "2026-11-01", "end": "2026-12-31", "carry": false,
		"amounts": []any{map[string]any{"from": "2026-11-01", "amount": 40000}}}}
	p := alice.wantProblem(http.MethodPost, "/import", doc, http.StatusUnprocessableEntity, codeValidationFailed)
	if len(p.Errors) != 1 || p.Errors[0].Field != "budgets[0].end" || p.Errors[0].Code != "invalid" {
		t.Fatalf("%+v", p.Errors)
	}
}

// Issue #214: the import and the export read "today" in the installation's
// time zone (Europe/Rome by default), not in UTC. Just after midnight in
// Rome a budget that ended yesterday there is over, so another budget of
// its category can be live, and the export's file is named after the
// local day.
func TestImportExportLocalDay(t *testing.T) {
	ts := newTestServer(t)
	ts.clock.Advance(13*time.Hour + 30*time.Minute) // 2026-11-30 23:30 UTC, 00:30 of 2026-12-01 in Rome
	alice := ts.register("alice")
	end := civil.MustParse("2026-11-30")
	doc := exportdoc.Document{Format: exportdoc.Format, Version: exportdoc.Version,
		Accounts: []exportdoc.Account{}, Merchants: []exportdoc.Merchant{}, Valuations: []exportdoc.Valuation{},
		Transactions: []exportdoc.Transaction{}, Transfers: []exportdoc.Transfer{}, Series: []exportdoc.Series{}, Occurrences: []exportdoc.Occurrence{},
		Categories: []exportdoc.Category{{Key: "cibo", Name: "Cibo", Color: "#16a34a", Icon: "utensils"}},
		Budgets: []exportdoc.Budget{
			{CategoryKey: "cibo", Period: "custom", Start: civil.MustParse("2026-11-01"), End: &end,
				Amounts: []exportdoc.BudgetAmount{{From: civil.MustParse("2026-11-01"), Amount: 30000}}},
			{CategoryKey: "cibo", Period: "month", Start: civil.MustParse("2026-12-01"),
				Amounts: []exportdoc.BudgetAmount{{From: civil.MustParse("2026-12-01"), Amount: 40000}}},
		}}
	alice.must(http.MethodPost, "/import", doc, http.StatusOK, nil)

	var got exportdoc.Document
	r := alice.must(http.MethodGet, "/export", nil, http.StatusOK, &got)
	if cd := r.header.Get("Content-Disposition"); cd != `attachment; filename="penny-export-2026-12-01.json"` {
		t.Fatalf("content disposition %q", cd)
	}
	if len(got.Budgets) != 2 {
		t.Fatalf("budgets %+v", got.Budgets)
	}
}
