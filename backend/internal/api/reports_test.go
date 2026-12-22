package api

import (
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// by=year buckets each category's net by calendar year, the first and last
// years clipped to the period.
func TestCategoriesByYear(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2024-12-31", "amount": -1000, "category_id": spesa.ID}) // before the period
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2025-03-10", "amount": -5000, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2025-12-31", "amount": -2000, "category_id": cibo.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-01-01", "amount": -6412, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": 1000, "category_id": spesa.ID})
	var cats struct{ Items []report.CategoryRow }
	alice.must(http.MethodGet, "/reports/categories?by=year&from=2025-01-01&to=2026-11-30", nil, http.StatusOK, &cats)
	rows := map[string]report.CategoryRow{}
	for _, r := range cats.Items {
		rows[*r.CategoryID] = r
	}
	parent, child := rows[cibo.ID], rows[spesa.ID]
	if len(cats.Items) != 2 || parent.Net != -12412 || parent.Own != -2000 || child.Net != -10412 || child.Out != -11412 || child.In != 1000 {
		t.Fatalf("%+v", cats.Items)
	}
	want := []struct {
		start string
		net   int64
	}{{"2025-01-01", -7000}, {"2026-01-01", -5412}}
	if len(parent.Buckets) != 2 {
		t.Fatalf("buckets %+v", parent.Buckets)
	}
	for i, w := range want {
		if b := parent.Buckets[i]; b.Start.String() != w.start || b.Net != w.net {
			t.Fatalf("bucket %d: %+v, want %+v", i, b, w)
		}
	}
}

func TestReportsEndToEnd(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 500000)
	broker := alice.account("Portafoglio titoli", "investment", "brokerage", 0)
	stipendio := alice.category("Stipendio", "")
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	ristoranti := alice.category("Ristoranti", cibo.ID)
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-27", "amount": 286000, "category_id": stipendio.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-29", "amount": -6412, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-30", "amount": -3850, "category_id": ristoranti.ID})
	alice.transfer(map[string]any{"from_account_id": acc.ID, "to_account_id": broker.ID, "date": "2026-11-27", "amount": 40000, "fee": 295})
	alice.must(http.MethodPost, "/accounts/"+broker.ID+"/valuations", map[string]any{"date": "2026-11-30", "value": 41000}, http.StatusCreated, nil)

	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary", nil, http.StatusOK, &sum)
	if s := sum.Summary; s.Income != 286000 || s.Expenses != 10262 || s.Invested != 40000 || s.InvestmentFees != 295 ||
		s.PutAside != 275738 || s.LeftOver != 235443 {
		t.Fatalf("%+v", s)
	}

	var flow struct {
		Nodes []report.Node
		Links []report.Link
	}
	alice.must(http.MethodGet, "/reports/cashflow?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &flow)
	// stipendio, total, cibo, investimenti, left over, spesa, ristoranti,
	// invested, spese di gestione
	if len(flow.Nodes) != 9 {
		t.Fatalf("%+v", flow.Nodes)
	}

	var cats struct{ Items []report.CategoryRow }
	alice.must(http.MethodGet, "/reports/categories?by=month&from=2026-10-01&to=2026-11-30", nil, http.StatusOK, &cats)
	// stipendio, cibo, spesa, ristoranti: management costs are not expenses
	if len(cats.Items) != 4 || len(cats.Items[0].Buckets) != 2 {
		t.Fatalf("%+v", cats.Items)
	}

	var nw struct{ Items []report.Point }
	alice.must(http.MethodGet, "/reports/net-worth?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &nw)
	if last := nw.Items[len(nw.Items)-1]; last.Value != 500000+286000-6412-3850-40000-295+41000 {
		t.Fatalf("%+v", last)
	}
	alice.must(http.MethodGet, "/reports/net-worth?from=2026-11-30&to=2026-11-30&account="+broker.ID, nil, http.StatusOK, &nw)
	if len(nw.Items) != 1 || nw.Items[0].Value != 41000 {
		t.Fatalf("one account: %+v", nw.Items)
	}

	var inv struct{ Items []report.AccountReturn }
	alice.must(http.MethodGet, "/reports/investments", nil, http.StatusOK, &inv)
	if len(inv.Items) != 1 || inv.Items[0].Total.Gain != 1000 || inv.Items[0].Total.Fees != 295 {
		t.Fatalf("%+v", inv.Items)
	}
	alice.wantProblem(http.MethodGet, "/reports/summary?from=2026-12-01&to=2026-11-01", nil, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.wantProblem(http.MethodGet, "/reports/categories?by=week", nil, http.StatusUnprocessableEntity, codeValidationFailed)
}

func TestReportsAreOwnDataOnly(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	bobAcc := bob.account("Conto corrente", "cash", "current", 0)
	bobBroker := bob.account("Portafoglio titoli", "investment", "brokerage", 0)
	bob.transaction(map[string]any{"account_id": bobAcc.ID, "date": "2026-11-27", "amount": 286000})
	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary", nil, http.StatusOK, &sum)
	if sum.Summary.Income != 0 {
		t.Fatalf("alice sees bob: %+v", sum.Summary)
	}
	alice.wantProblem(http.MethodGet, "/reports/investments?account="+bobBroker.ID, nil, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodGet, "/reports/net-worth?account="+bobAcc.ID, nil, http.StatusNotFound, codeNotFound)
}

// The movements report (issue #180): the same total as the summary, its
// filters, and nothing of another user's.
func TestMovementsReport(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	carta := alice.account("Carta di credito", "cash", "credit_card", 0)
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	stipendio := alice.category("Stipendio", "")
	super := alice.merchant("Supermercato")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-04", "amount": -6258, "category_id": spesa.ID, "merchant_id": super.ID, "description": "Spesa settimanale"})
	alice.transaction(map[string]any{"account_id": carta.ID, "date": "2026-11-17", "amount": -3500, "category_id": cibo.ID, "description": "Pizzeria Il Forno"})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-18", "amount": 1000, "category_id": spesa.ID, "merchant_id": super.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-27", "amount": 286000, "category_id": stipendio.ID})

	var sum struct{ Summary report.Summary }
	alice.must(http.MethodGet, "/reports/summary?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &sum)
	var r report.MovementReport
	alice.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30", nil, http.StatusOK, &r)
	if r.Total != sum.Summary.Expenses || r.Count != 2 || len(r.Days) != 30 || r.Largest == nil || r.Largest.Description != "Spesa settimanale" ||
		*r.Largest.MerchantID != super.ID {
		t.Fatalf("expenses %+v, summary %+v", r, sum.Summary)
	}
	alice.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30&kind=income", nil, http.StatusOK, &r)
	if r.Total != 286000 || r.Count != 1 {
		t.Fatalf("income %+v", r)
	}
	alice.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30&account="+carta.ID, nil, http.StatusOK, &r)
	if r.Total != 3500 {
		t.Fatalf("account %+v", r)
	}
	alice.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30&merchant="+super.ID+"&category="+cibo.ID, nil, http.StatusOK, &r)
	if r.Total != 5258 || len(r.Merchants) != 1 {
		t.Fatalf("merchant and category %+v", r)
	}
	alice.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30&merchant=none&amount_min=3000&origin=manual", nil, http.StatusOK, &r)
	if r.Total != 3500 {
		t.Fatalf("no merchant, over 30 €, by hand %+v", r)
	}
	alice.wantProblem(http.MethodGet, "/reports/movements?origin=x", nil, http.StatusUnprocessableEntity, "validation_failed")
	alice.wantProblem(http.MethodGet, "/reports/movements?kind=transfers", nil, http.StatusUnprocessableEntity, "validation_failed")
	alice.wantProblem(http.MethodGet, "/reports/movements?from=2026-11-30&to=2026-11-01", nil, http.StatusUnprocessableEntity, "validation_failed")

	bob := ts.register("bob")
	bob.must(http.MethodGet, "/reports/movements?from=2026-11-01&to=2026-11-30&account="+acc.ID, nil, http.StatusOK, &r)
	if r.Total != 0 || r.Count != 0 || r.Largest != nil {
		t.Fatalf("bob sees %+v", r)
	}
}

// The year in review (issue #235): the current year up to today against
// the same days of the one before, a series posted by the server named
// with what it cost, and a later year refused.
func TestReportYear(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 100000)
	spesa := alice.category("Spesa", "")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2025-04-10", "amount": -4000, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2025-12-10", "amount": -9000, "category_id": spesa.ID}) // after 30 November
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-03-10", "amount": -6000, "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-12-20", "amount": -7000, "category_id": spesa.ID}) // after today
	s := alice.series(map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -1199, "description": "Telefono",
		"every_n": 1, "unit": "month", "start_date": "2026-11-30", "auto_post": true})

	var y report.YearReview
	alice.must(http.MethodGet, "/reports/year", nil, http.StatusOK, &y)
	if y.Year != 2026 || !y.Partial || y.To.String() != "2026-11-30" || y.Previous.To.String() != "2025-11-30" {
		t.Fatalf("period %+v", y)
	}
	if len(y.Categories) != 2 || *y.Categories[0].CategoryID != spesa.ID || y.Categories[0].Spent != 6000 || y.Categories[0].Previous != 4000 {
		t.Fatalf("categories %+v", y.Categories)
	}
	if y.Recurring.Total != 1199 || len(y.Recurring.Series) != 1 || y.Recurring.Series[0].SeriesID != s.ID || len(y.Recurring.New) != 1 {
		t.Fatalf("recurring %+v", y.Recurring)
	}
	// The account opens today: on 31 December 2025 only its earlier
	// movements count, its opening balance not yet.
	if y.Movements.Count != 2 || y.NetWorth.Start != -13000 || y.NetWorth.End != 100000-13000-6000-1199 {
		t.Fatalf("movements %+v, net worth %+v", y.Movements, y.NetWorth)
	}
	alice.must(http.MethodGet, "/reports/year?year=2025", nil, http.StatusOK, &y)
	if y.Partial || y.To.String() != "2025-12-31" || y.Summary.Expenses != 13000 {
		t.Fatalf("2025 %+v", y)
	}
	for _, q := range []string{"2027", "abc", "1899"} {
		if p := alice.wantProblem(http.MethodGet, "/reports/year?year="+q, nil, http.StatusUnprocessableEntity, "validation_failed"); len(p.Errors) != 1 || p.Errors[0].Field != "year" {
			t.Fatalf("%s: %+v", q, p)
		}
	}
}

func TestReportYears(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	conto := alice.account("Conto corrente", "cash", "current", 100000)
	for _, x := range []struct {
		date   string
		amount int
	}{{"2024-05-10", -4000}, {"2025-05-10", -6000}, {"2026-05-10", 20000}} {
		alice.must(http.MethodPost, "/transactions", map[string]any{"account_id": conto.ID, "date": x.date, "amount": x.amount, "description": "Prova"}, http.StatusCreated, nil)
	}
	var y report.YearsReview
	alice.must(http.MethodGet, "/reports/years", nil, http.StatusOK, &y)
	if len(y.Years) != 5 || y.Years[0].Year != 2022 || !y.Partial || y.To.String() != "2026-11-30" || y.Summary.Expenses != 10000 || y.Summary.Income != 20000 {
		t.Fatalf("%+v", y)
	}
	if n := y.NetWorth; n.Start != 0 || n.Opening != 100000 || n.End != 110000 {
		t.Fatalf("net worth %+v", n)
	}
	alice.must(http.MethodGet, "/reports/years?from=2024&to=2025", nil, http.StatusOK, &y)
	if len(y.Years) != 2 || y.Partial || len(y.Categories) != 1 || y.Categories[0].Total != 10000 {
		t.Fatalf("%+v", y)
	}
	for _, c := range []struct{ query, field, code string }{
		{"to=2027", "to", "invalid"},
		{"from=abc", "from", "invalid"},
		{"from=1899", "from", "invalid"},
		{"from=2025&to=2024", "to", "before_from"},
		{"from=1950", "to", "range_too_long"},
	} {
		p := alice.wantProblem(http.MethodGet, "/reports/years?"+c.query, nil, http.StatusUnprocessableEntity, "validation_failed")
		if len(p.Errors) != 1 || p.Errors[0].Field != c.field || p.Errors[0].Code != c.code {
			t.Fatalf("%s: %+v", c.query, p.Errors)
		}
	}
	bob := ts.register("bob")
	bob.must(http.MethodGet, "/reports/years", nil, http.StatusOK, &y)
	if y.Summary.Income != 0 || len(y.Categories) != 0 || y.NetWorth.End != 0 {
		t.Fatalf("bob sees %+v", y)
	}
}
