package api

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
	"github.com/M4RC02U1F4A4/penny/backend/internal/sure"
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

func TestImportIntoNonEmptyUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.merchant("Supermercato")
	alice.wantProblem(http.MethodPost, "/import", demoDoc(t), http.StatusConflict, "user_not_empty")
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

func TestImportConvertedSureExport(t *testing.T) {
	data, err := os.ReadFile("../sure/testdata/all.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := sure.Convert(data, sure.Options{Today: civil.MustParse("2026-11-30")})
	if err != nil {
		t.Fatal(err)
	}
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.must(http.MethodPost, "/import", doc, http.StatusOK, nil)
	var page store.TransferPage
	alice.must(http.MethodGet, "/transfers", nil, http.StatusOK, &page)
	if len(page.Items) != 1 || len(page.Items[0].LegIDs) != 2 {
		t.Fatalf("%+v", page.Items)
	}
}
