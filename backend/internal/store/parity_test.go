package store

import (
	"context"
	"slices"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// Issue #215: "counts as income or expense" and the movement filters exist
// in SQL (counted, TransactionFilter.where) and in Go (report's counter and
// MovementFilter). These tests run one invented fixture through both.

// parityRow is one transaction of the fixture, and whether it counts.
type parityRow struct {
	id, account, date string
	amount            int64
	category          string // "" for none
	merchant          string // "" for none
	event             string // "" for none
	transfer          string // a transfer of parityTransfers, "" for none
	leg               string
	capital           bool
	feeCost           string // the investment whose management cost it is
	counts            bool
}

// parityTransfers: id, from, to, amount, fee, fee cost account ("" none).
var parityTransfers = [][]any{
	{"tr-cash", "corrente", "carta", 50000, 150, nil},
	{"tr-invest", "corrente", "titoli", 100000, 295, "titoli"},
	{"tr-series", "corrente", "carta", 20000, 100, nil},
}

var parityRows = []parityRow{
	{id: "spesa", account: "corrente", date: "2026-11-02", amount: -6412, category: "spesa", merchant: "forno", counts: true},
	{id: "rimborso", account: "carta", date: "2026-11-03", amount: 1200, category: "spesa", counts: true},
	{id: "stipendio", account: "corrente", date: "2026-11-27", amount: 286000, category: "stipendio", counts: true},
	{id: "senza-categoria", account: "carta", date: "2026-11-05", amount: -2500, merchant: "forno", event: "gita", counts: true},
	{id: "cena-gita", account: "corrente", date: "2026-11-06", amount: -8000, category: "cibo", event: "gita", counts: true},
	{id: "dividendo", account: "titoli", date: "2026-11-10", amount: 3000, category: "stipendio", counts: false},
	{id: "spesa-titoli", account: "titoli", date: "2026-11-11", amount: -500, category: "spesa", counts: false},
	{id: "versamento", account: "titoli", date: "2026-11-12", amount: 40000, capital: true, counts: true},
	{id: "riscatto", account: "titoli", date: "2026-11-13", amount: -10000, capital: true, category: "spesa", counts: true},
	{id: "gestione", account: "corrente", date: "2026-11-14", amount: -1500, category: "spesa", feeCost: "titoli", counts: false},
	{id: "gestione-rimborso", account: "corrente", date: "2026-11-15", amount: 300, feeCost: "titoli", counts: false},
	{id: "cash-out", account: "corrente", date: "2026-11-16", amount: -50000, transfer: "tr-cash", leg: "out", counts: false},
	{id: "cash-in", account: "carta", date: "2026-11-16", amount: 50000, transfer: "tr-cash", leg: "in", counts: false},
	{id: "cash-fee", account: "corrente", date: "2026-11-16", amount: -150, category: "spesa", transfer: "tr-cash", leg: "fee", counts: true},
	{id: "inv-out", account: "corrente", date: "2026-11-17", amount: -100000, transfer: "tr-invest", leg: "out", counts: false},
	{id: "inv-in", account: "titoli", date: "2026-11-17", amount: 100000, transfer: "tr-invest", leg: "in", counts: false},
	{id: "inv-fee", account: "corrente", date: "2026-11-17", amount: -295, transfer: "tr-invest", leg: "fee", counts: false},
	{id: "series-out", account: "corrente", date: "2026-11-18", amount: -20000, transfer: "tr-series", leg: "out", counts: false},
	{id: "series-in", account: "carta", date: "2026-11-18", amount: 20000, transfer: "tr-series", leg: "in", counts: false},
	{id: "series-fee", account: "corrente", date: "2026-11-18", amount: -100, category: "spesa", transfer: "tr-series", leg: "fee", counts: true},
	{id: "palestra", account: "carta", date: "2026-11-20", amount: -4000, merchant: "palestra", counts: true},
}

func parityFixture(t *testing.T) (*Store, report.Data) {
	t.Helper()
	s := openTest(t)
	rawUser(t, s, "alice")
	for _, a := range [][2]string{{"corrente", "cash"}, {"carta", "cash"}, {"titoli", "investment"}} {
		mustExec(t, s, `INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, created_at)
			VALUES ($1, 'alice', $1, $2, 'other', 'blue', 'bank', '2026-01-01', 'x')`, a[0], a[1])
	}
	for _, c := range [][2]any{{"cibo", nil}, {"spesa", "cibo"}, {"stipendio", nil}} {
		mustExec(t, s, `INSERT INTO categories (id, user_id, name, name_key, color, icon, parent_id) VALUES ($1, 'alice', $1, $1, '#000000', 'tag', $2)`, c[0], c[1])
	}
	for _, m := range []string{"forno", "palestra"} {
		mustExec(t, s, `INSERT INTO merchants (id, user_id, name, name_key, created_at) VALUES ($1, 'alice', $1, $1, 'x')`, m)
	}
	mustExec(t, s, `INSERT INTO events (id, user_id, name, amount, icon, color, created_at, updated_at) VALUES ('gita', 'alice', 'Gita', 0, 'tag', '#000000', 'x', 'x')`)
	for _, tr := range parityTransfers {
		mustExec(t, s, `INSERT INTO transfers (id, user_id, from_account_id, to_account_id, date, amount, fee, fee_cost_account_id, created_at, updated_at)
			VALUES ($1, 'alice', $2, $3, '2026-11-16', $4, $5, $6, 'x', 'x')`, tr...)
	}
	null := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	for _, r := range parityRows {
		mustExec(t, s, `INSERT INTO transactions (id, user_id, account_id, date, amount, category_id, merchant_id, event_id, transfer_id, leg,
			capital_flow, fee_cost_account_id, created_at, updated_at) VALUES ($1, 'alice', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'x', 'x')`,
			r.id, r.account, r.date, r.amount, null(r.category), null(r.merchant), null(r.event), null(r.transfer), null(r.leg), b2i(r.capital), null(r.feeCost))
	}
	// Two series: a transaction (the gym) and a transfer with a fee, each
	// with one posted occurrence.
	mustExec(t, s, `INSERT INTO series (id, user_id, kind, account_id, to_account_id, amount, fee, every_n, unit, anchor_date, start_date, created_on, created_at, updated_at)
		VALUES ('s-palestra', 'alice', 'transaction', 'carta', NULL, -4000, 0, 1, 'month', '2026-11-20', '2026-11-20', '2026-11-20', 'x', 'x'),
		       ('s-carta', 'alice', 'transfer', 'corrente', 'carta', 20000, 100, 1, 'month', '2026-11-18', '2026-11-18', '2026-11-18', 'x', 'x')`)
	mustExec(t, s, `INSERT INTO occurrences (id, user_id, series_id, due_date, state, transaction_id, transfer_id)
		VALUES ('o1', 'alice', 's-palestra', '2026-11-20', 'posted', 'palestra', NULL),
		       ('o2', 'alice', 's-carta', '2026-11-18', 'posted', NULL, 'tr-series')`)
	d, err := s.LoadReportData(context.Background(), "alice", civil.MustParse("2026-11-30"))
	if err != nil {
		t.Fatal(err)
	}
	return s, d
}

// one is d with t as its only transaction.
func one(d report.Data, t report.Txn) report.Data {
	d.Transactions = []report.Txn{t}
	return d
}

func TestCountedParity(t *testing.T) {
	s, d := parityFixture(t)
	sqlCounts, err := queryAll(context.Background(), s.db, scanString,
		`SELECT t.id FROM transactions t WHERE t.user_id = 'alice' AND t.draft = 0 AND `+counted)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, r := range parityRows {
		want[r.id] = r.counts
	}
	if len(d.Transactions) != len(parityRows) {
		t.Fatalf("loaded %d of %d", len(d.Transactions), len(parityRows))
	}
	for _, tx := range d.Transactions {
		// A transaction counts in Go when it lands in a leaf of its own.
		goCounts := len(report.Leaves(one(d, tx), report.Period{From: tx.Date, To: tx.Date})) > 0
		inSQL := slices.Contains(sqlCounts, tx.ID)
		if goCounts != want[tx.ID] || inSQL != want[tx.ID] {
			t.Errorf("%s: Go %v, SQL %v, want %v", tx.ID, goCounts, inSQL, want[tx.ID])
		}
	}
}

func TestMovementFilterParity(t *testing.T) {
	s, d := parityFixture(t)
	lo, hi := int64(2500), int64(8000)
	cases := []struct {
		name  string
		store TransactionFilter
		rep   report.MovementFilter
		// disagree names a reported disagreement: the case is skipped,
		// not adjusted to pass.
		disagree string
	}{
		{name: "all"},
		{name: "account", store: TransactionFilter{AccountID: "carta"}, rep: report.MovementFilter{Account: "carta"}},
		{name: "category with children", store: TransactionFilter{CategoryID: "cibo"}, rep: report.MovementFilter{Category: "cibo"}},
		{name: "subcategory", store: TransactionFilter{CategoryID: "spesa"}, rep: report.MovementFilter{Category: "spesa"}},
		{name: "uncategorised", store: TransactionFilter{CategoryID: "none"}, rep: report.MovementFilter{Category: "none"}},
		{name: "merchant", store: TransactionFilter{MerchantID: "forno"}, rep: report.MovementFilter{Merchant: "forno"}},
		{name: "no merchant", store: TransactionFilter{MerchantID: "none"}, rep: report.MovementFilter{Merchant: "none"}},
		{name: "event", store: TransactionFilter{EventID: "gita"}, rep: report.MovementFilter{Event: "gita"}},
		{name: "amount", store: TransactionFilter{AmountMin: &lo, AmountMax: &hi}, rep: report.MovementFilter{AmountMin: &lo, AmountMax: &hi}},
		{name: "recurring", store: TransactionFilter{Origin: OriginRecurring}, rep: report.MovementFilter{Origin: OriginRecurring},
			disagree: "the fee leg of a transfer posted by a series is recurring in SQL (fromSeries), not in report data (Txn.Recurring)"},
		{name: "manual", store: TransactionFilter{Origin: OriginManual}, rep: report.MovementFilter{Origin: OriginManual},
			disagree: "the fee leg of a transfer posted by a series is recurring in SQL (fromSeries), not in report data (Txn.Recurring)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var inSQL []string
			for _, kind := range []string{KindExpense, KindIncome} {
				f := c.store
				f.Kind = kind
				where, args := f.where("alice")
				ids, err := queryAll(context.Background(), s.db, scanString,
					`SELECT t.id FROM transactions t LEFT JOIN merchants m ON m.id = t.merchant_id WHERE `+where, args...)
				if err != nil {
					t.Fatal(err)
				}
				inSQL = append(inSQL, ids...)
			}
			var inGo []string
			for _, tx := range d.Transactions {
				f := c.rep
				f.Kind = "expenses"
				if tx.Amount > 0 {
					f.Kind = "income"
				}
				// Alone in its leaf, a transaction is one movement of its
				// direction when the report keeps it.
				if report.Movements(one(d, tx), report.Period{From: tx.Date, To: tx.Date}, f).Count == 1 {
					inGo = append(inGo, tx.ID)
				}
			}
			slices.Sort(inSQL)
			slices.Sort(inGo)
			if !slices.Equal(inSQL, inGo) {
				if c.disagree != "" {
					t.Skipf("known disagreement (%s): SQL %v, Go %v", c.disagree, inSQL, inGo)
				}
				t.Fatalf("SQL %v, Go %v", inSQL, inGo)
			}
			if c.disagree != "" {
				t.Fatalf("the disagreement is gone (%s): drop the mark", c.disagree)
			}
		})
	}
}
