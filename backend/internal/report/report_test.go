package report

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

var d = civil.MustParse

func s(v string) *string { return &v }

// book builds invented ledgers for the tests.
type book struct {
	Data
	n int
}

func newBook() *book {
	b := &book{}
	b.Accounts = []Account{
		{ID: "corrente", Kind: ledger.Cash, OpeningDate: d("2024-01-01")},
		{ID: "carta", Kind: ledger.Cash, OpeningDate: d("2024-01-01")},
		{ID: "titoli", Kind: ledger.Investment, OpeningDate: d("2024-01-01")},
		{ID: "pensione", Kind: ledger.Investment, OpeningDate: d("2024-01-01")},
	}
	b.Categories = []Category{
		{ID: "cibo"}, {ID: "spesa", ParentID: s("cibo")}, {ID: "ristoranti", ParentID: s("cibo")},
		{ID: "abbonamenti"}, {ID: "stipendio"}, {ID: "commissioni"}, {ID: "gestione"},
	}
	return b
}

func (b *book) tx(account, date string, amount int64, category string) {
	var c *string
	if category != "" {
		c = s(category)
	}
	b.Transactions = append(b.Transactions, Txn{AccountID: account, Date: d(date), Amount: amount, CategoryID: c})
}

// transfer adds a transfer and its legs as the store would; feeCategory is
// the fee leg's category.
func (b *book) transfer(from, to, date string, amount, fee int64, payer, cost, feeCategory string) {
	b.n++
	id := fmt.Sprint("tr", b.n)
	tr := Transfer{ID: id, From: from, To: to, Date: d(date), Amount: amount, Fee: fee}
	if cost != "" {
		tr.FeeCostAccount = s(cost)
	}
	b.Transfers = append(b.Transfers, tr)
	b.Transactions = append(b.Transactions,
		Txn{AccountID: from, Date: d(date), Amount: -amount, TransferID: s(id), Leg: "out"},
		Txn{AccountID: to, Date: d(date), Amount: amount, TransferID: s(id), Leg: "in"})
	if fee > 0 {
		b.Transactions = append(b.Transactions, Txn{AccountID: payer, Date: d(date), Amount: -fee, CategoryID: s(feeCategory), TransferID: s(id), Leg: "fee"})
	}
}

func (b *book) valuation(account, date string, value int64) {
	b.Valuations = append(b.Valuations, Valuation{AccountID: account, Date: d(date), Value: value})
}

var november = Period{d("2026-11-01"), d("2026-11-30")}

func rowOf(rows []CategoryRow, id string) CategoryRow {
	for _, r := range rows {
		if (id == "" && r.CategoryID == nil) || (r.CategoryID != nil && *r.CategoryID == id) {
			return r
		}
	}
	return CategoryRow{}
}

func TestRefundNetsExpense(t *testing.T) {
	b := newBook()
	b.tx("carta", "2026-11-05", -2399, "abbonamenti")
	b.tx("corrente", "2026-11-27", 1199, "abbonamenti")
	b.tx("corrente", "2026-11-27", 286000, "stipendio")
	if r := rowOf(Categories(b.Data, november, ""), "abbonamenti"); r.Net != -1200 || r.Out != -2399 || r.In != 1199 {
		t.Fatalf("%+v", r)
	}
	sum := Summarise(b.Data, november)
	if sum.Income != 286000 || sum.Expenses != 1200 {
		t.Fatalf("%+v", sum)
	}
}

func TestParentIncludesChildren(t *testing.T) {
	b := newBook()
	b.tx("carta", "2026-11-30", -3850, "ristoranti")
	b.tx("corrente", "2026-11-29", -6412, "spesa")
	b.tx("corrente", "2026-11-10", -1000, "cibo")
	rows := Categories(b.Data, november, "month")
	if r := rowOf(rows, "cibo"); r.Net != -11262 || r.Own != -1000 || r.Buckets[0].Net != -11262 {
		t.Fatalf("%+v", r)
	}
	if r := rowOf(rows, "spesa"); r.Net != -6412 || *r.ParentID != "cibo" {
		t.Fatalf("%+v", r)
	}
}

func TestUncategorisedGroup(t *testing.T) {
	b := newBook()
	b.tx("carta", "2026-11-29", -2140, "")
	if r := rowOf(Categories(b.Data, november, ""), ""); r.Net != -2140 {
		t.Fatalf("%+v", r)
	}
}

func TestInvestmentAccountTransactionsExcluded(t *testing.T) {
	b := newBook()
	b.tx("titoli", "2026-11-15", 4500, "")
	b.tx("titoli", "2026-11-15", -1170, "")
	if sum := Summarise(b.Data, november); sum.Income != 0 || sum.Expenses != 0 {
		t.Fatalf("%+v", sum)
	}
}

func TestFeeLegsAreExpenses(t *testing.T) {
	b := newBook()
	b.transfer("corrente", "titoli", "2026-11-27", 40000, 295, "corrente", "titoli", "gestione")
	b.transfer("corrente", "carta", "2026-11-28", 5000, 150, "corrente", "", "commissioni")
	rows := Categories(b.Data, november, "")
	if rowOf(rows, "gestione").Net != -295 || rowOf(rows, "commissioni").Net != -150 {
		t.Fatalf("%+v", rows)
	}
	if sum := Summarise(b.Data, november); sum.Expenses != 445 || sum.Invested != 40000 {
		t.Fatalf("%+v", sum)
	}
}

func TestInvestedNetOfWithdrawals(t *testing.T) {
	b := newBook()
	b.transfer("corrente", "titoli", "2026-11-03", 40000, 0, "", "", "")
	b.transfer("titoli", "corrente", "2026-11-20", 10000, 200, "corrente", "titoli", "gestione")
	b.transfer("titoli", "pensione", "2026-11-21", 5000, 0, "", "", "")
	if sum := Summarise(b.Data, november); sum.Invested != 30000 {
		t.Fatalf("%+v", sum)
	}
}

func TestFeePaidByInvestmentReducesInvested(t *testing.T) {
	b := newBook()
	b.transfer("corrente", "pensione", "2026-11-15", 10000, 200, "pensione", "pensione", "gestione")
	sum := Summarise(b.Data, november)
	if sum.Invested != 9800 || sum.Expenses != 200 || sum.LeftOver != -10000 {
		t.Fatalf("%+v", sum)
	}
}

func TestArchivedAccountsIncluded(t *testing.T) {
	// Archiving is not a property reports see: an account that stopped
	// being used still counts on the dates it was used.
	b := newBook()
	b.Accounts = append(b.Accounts, Account{ID: "vecchio", Kind: ledger.Cash, OpeningDate: d("2020-01-01"), OpeningBalance: 50000})
	b.tx("vecchio", "2026-11-02", -1000, "abbonamenti")
	if sum := Summarise(b.Data, november); sum.Expenses != 1000 {
		t.Fatalf("%+v", sum)
	}
	if nw := NetWorth(b.Data, Period{d("2026-11-01"), d("2026-11-03")}); nw[2].Value != 49000 {
		t.Fatalf("%+v", nw)
	}
}

func TestSummaryAddsUp(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 286000, "stipendio")
	b.tx("corrente", "2026-11-10", -6412, "spesa")
	b.transfer("corrente", "titoli", "2026-11-27", 60000, 295, "corrente", "titoli", "gestione")
	sum := Summarise(b.Data, november)
	if sum.Income-sum.Expenses-sum.Invested != sum.LeftOver || sum.PutAside != sum.Income-sum.Expenses {
		t.Fatalf("%+v", sum)
	}
	if *sum.PutAsideBP != 9765 { // (286000 − 6707) / 286000
		t.Fatalf("put aside %d", *sum.PutAsideBP)
	}
}

func nodeBy(sk Sankey, id string) *Node {
	for i := range sk.Nodes {
		if sk.Nodes[i].ID == id {
			return &sk.Nodes[i]
		}
	}
	return nil
}

func TestLeafNetting(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-05", -5000, "spesa")
	b.tx("corrente", "2026-11-06", 7000, "spesa")
	b.tx("corrente", "2026-11-07", -3000, "ristoranti")
	sk := Cashflow(b.Data, november)
	in := nodeBy(sk, "in:spesa")
	if in == nil || in.Value != 2000 || *in.ParentID != "cibo" || in.Kind != NodeIncomeLeaf {
		t.Fatalf("%+v", sk.Nodes)
	}
	if nodeBy(sk, "out:spesa") != nil {
		t.Fatal("spesa is also an expense")
	}
}

func TestOtherOfParent(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-05", -1000, "cibo")
	b.tx("corrente", "2026-11-07", -3000, "ristoranti")
	sk := Cashflow(b.Data, november)
	if n := nodeBy(sk, "out:other:cibo"); n == nil || n.Value != 1000 || n.Leaf != LeafOtherOfParent {
		t.Fatalf("%+v", sk.Nodes)
	}
	if g := nodeBy(sk, "group:cibo"); g == nil || g.Value != 4000 || g.Column != 3 {
		t.Fatalf("%+v", g)
	}
}

func TestSingleLeafParentHasNoColumn4(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-07", -3000, "ristoranti")
	b.tx("corrente", "2026-11-08", -1199, "abbonamenti")
	sk := Cashflow(b.Data, november)
	for _, n := range sk.Nodes {
		if n.Column == 4 {
			t.Fatalf("column 4: %+v", n)
		}
	}
	if g := nodeBy(sk, "group:cibo"); g == nil || g.Value != 3000 {
		t.Fatalf("%+v", sk.Nodes)
	}
}

func TestZeroLeafDropped(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-05", -1199, "abbonamenti")
	b.tx("corrente", "2026-11-06", 1199, "abbonamenti")
	sk := Cashflow(b.Data, november)
	if nodeBy(sk, "group:abbonamenti") != nil || nodeBy(sk, "in:abbonamenti") != nil {
		t.Fatalf("%+v", sk.Nodes)
	}
}

func TestNegativeLeftOverBecomesFromSavings(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-05", -130000, "spesa")
	sk := Cashflow(b.Data, november)
	if n := nodeBy(sk, "from_savings"); n == nil || n.Value != 30000 || n.Column != 1 {
		t.Fatalf("%+v", sk.Nodes)
	}
	if nodeBy(sk, "left_over") != nil {
		t.Fatal("left over shown")
	}
}

func TestNetWithdrawalBecomesFromInvestments(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.transfer("titoli", "corrente", "2026-11-20", 50000, 0, "", "", "")
	sk := Cashflow(b.Data, november)
	if n := nodeBy(sk, "from_investments"); n == nil || n.Value != 50000 {
		t.Fatalf("%+v", sk.Nodes)
	}
	if n := nodeBy(sk, "left_over"); n == nil || n.Value != 150000 {
		t.Fatalf("%+v", sk.Nodes)
	}
}

// TestEveryNodeBalances builds seeded random invented ledgers and checks
// that, for every node, what comes in equals what goes out, with every link
// positive.
func TestEveryNodeBalances(t *testing.T) {
	cats := []string{"", "cibo", "spesa", "ristoranti", "abbonamenti", "stipendio", "commissioni"}
	accounts := []string{"corrente", "carta", "titoli", "pensione"}
	for seed := range 200 {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		b := newBook()
		for range 40 {
			day := fmt.Sprintf("2026-11-%02d", 1+r.IntN(30))
			switch r.IntN(4) {
			case 0:
				b.tx("corrente", day, int64(r.IntN(300000)), cats[r.IntN(len(cats))])
			case 1, 2:
				b.tx(accounts[r.IntN(2)], day, -int64(1+r.IntN(50000)), cats[r.IntN(len(cats))])
			default:
				from, to := accounts[r.IntN(4)], accounts[r.IntN(4)]
				if from == to {
					continue
				}
				fee := int64(r.IntN(3)) * 150
				payer := from
				if r.IntN(2) == 0 {
					payer = to
				}
				b.transfer(from, to, day, int64(1+r.IntN(80000)), fee, payer, "", "gestione")
			}
		}
		sk := Cashflow(b.Data, november)
		in, out := map[string]int64{}, map[string]int64{}
		for _, l := range sk.Links {
			if l.Value <= 0 {
				t.Fatalf("seed %d: link %+v", seed, l)
			}
			out[l.Source] += l.Value
			in[l.Target] += l.Value
		}
		for _, n := range sk.Nodes {
			switch n.Column {
			case 1:
				if out[n.ID] != n.Value {
					t.Fatalf("seed %d: source %s %d out of %d", seed, n.ID, out[n.ID], n.Value)
				}
			case 2:
				if in[n.ID] != n.Value || out[n.ID] != n.Value {
					t.Fatalf("seed %d: total in %d out %d value %d", seed, in[n.ID], out[n.ID], n.Value)
				}
			case 3:
				if in[n.ID] != n.Value || (out[n.ID] != 0 && out[n.ID] != n.Value) {
					t.Fatalf("seed %d: group %s in %d out %d value %d", seed, n.ID, in[n.ID], out[n.ID], n.Value)
				}
			case 4:
				if in[n.ID] != n.Value {
					t.Fatalf("seed %d: leaf %s", seed, n.ID)
				}
			}
		}
	}
}

// Returns.

func investmentBook(opening string, balance int64) *book {
	b := newBook()
	b.Accounts[2] = Account{ID: "titoli", Kind: ledger.Investment, OpeningDate: d(opening), OpeningBalance: balance}
	return b
}

func yearOf(r AccountReturn, y int) YearReturn {
	for _, x := range r.Years {
		if x.Year == y {
			return x
		}
	}
	return YearReturn{}
}

func TestModifiedDietz(t *testing.T) {
	b := investmentBook("2024-12-31", 1000000)
	b.valuation("titoli", "2024-12-31", 1000000)
	b.transfer("corrente", "titoli", "2025-07-01", 100000, 0, "", "", "")
	b.valuation("titoli", "2025-12-31", 1150000)
	y := yearOf(Returns(b.Data, "titoli", d("2026-11-30")), 2025)
	if y.StartValue != 1000000 || y.NetPaidIn != 100000 || y.EndValue != 1150000 || y.Gain != 50000 || *y.ReturnBP != 476 {
		t.Fatalf("%+v %d", y, *y.ReturnBP)
	}
}

func TestDecemberDepositWeighsLess(t *testing.T) {
	b := investmentBook("2024-12-31", 1000000)
	b.valuation("titoli", "2024-12-31", 1000000)
	b.transfer("corrente", "titoli", "2025-12-01", 100000, 0, "", "", "")
	b.valuation("titoli", "2025-12-31", 1150000)
	if y := yearOf(Returns(b.Data, "titoli", d("2026-11-30")), 2025); *y.ReturnBP != 496 {
		t.Fatalf("%d", *y.ReturnBP)
	}
}

func TestFirstYearStartsAtOpening(t *testing.T) {
	b := investmentBook("2024-09-10", 0)
	b.transfer("corrente", "titoli", "2024-09-10", 600000, 0, "", "", "")
	b.transfer("corrente", "titoli", "2024-10-10", 600000, 0, "", "", "")
	b.valuation("titoli", "2024-12-31", 1248000)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	y := r.Years[0]
	if y.Year != 2024 || y.From.String() != "2024-09-10" || y.StartValue != 0 || y.NetPaidIn != 1200000 || y.Gain != 48000 {
		t.Fatalf("%+v", y)
	}
	if len(r.Years) != 3 {
		t.Fatalf("years %d", len(r.Years))
	}
}

func TestOpeningCountsAsPaidIn(t *testing.T) {
	b := investmentBook("2026-01-01", 500000)
	b.valuation("titoli", "2026-06-30", 500000)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if y := r.Years[0]; y.Gain != 0 || y.NetPaidIn != 500000 || *y.ReturnBP != 0 {
		t.Fatalf("%+v", y)
	}
	if r.Total.NetPaidIn != 500000 || r.Total.Gain != 0 {
		t.Fatalf("%+v", r.Total)
	}
}

func TestGainFollowsValuations(t *testing.T) {
	b := investmentBook("2025-01-01", 1000000)
	b.valuation("titoli", "2025-10-31", 1050000)
	b.valuation("titoli", "2026-03-31", 1100000)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	y25, y26 := yearOf(r, 2025), yearOf(r, 2026)
	if y25.LastValuation == nil || y25.LastValuation.String() != "2025-10-31" || y25.Gain != 50000 {
		t.Fatalf("%+v", y25)
	}
	if y26.StartValue != 1050000 || y26.Gain != 50000 || y26.LastValuation.String() != "2026-03-31" {
		t.Fatalf("%+v", y26)
	}
}

func TestFeesNotSubtracted(t *testing.T) {
	b := investmentBook("2026-01-01", 0)
	b.transfer("corrente", "titoli", "2026-01-01", 100000, 295, "corrente", "titoli", "gestione")
	b.valuation("titoli", "2026-11-30", 105000)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if y := r.Years[0]; y.Gain != 5000 || y.Fees != 295 || y.NetPaidIn != 100000 {
		t.Fatalf("%+v", y)
	}
	if r.Total.Fees != 295 {
		t.Fatalf("%+v", r.Total)
	}
}

func TestFeePaidByInvestmentNotSubtracted(t *testing.T) {
	b := investmentBook("2026-01-01", 0)
	b.transfer("corrente", "titoli", "2026-01-01", 100000, 200, "titoli", "titoli", "gestione")
	b.valuation("titoli", "2026-11-30", 104800)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if y := r.Years[0]; y.NetPaidIn != 99800 || y.Gain != 5000 || y.Fees != 200 {
		t.Fatalf("%+v", y)
	}
}

func TestDividendIsGain(t *testing.T) {
	b := investmentBook("2026-01-01", 100000)
	b.tx("titoli", "2026-06-15", 4500, "")
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if y := r.Years[0]; y.Gain != 4500 || y.NetPaidIn != 100000 || y.EndValue != 104500 {
		t.Fatalf("%+v", y)
	}
}

func TestTotalRow(t *testing.T) {
	b := investmentBook("2024-09-10", 0)
	b.transfer("corrente", "titoli", "2024-09-10", 1200000, 0, "", "", "")
	b.transfer("corrente", "titoli", "2025-03-01", 480000, 0, "", "", "")
	b.transfer("corrente", "titoli", "2026-03-01", 400000, 0, "", "", "")
	b.valuation("titoli", "2026-11-27", 2345000)
	tot := Returns(b.Data, "titoli", d("2026-11-30")).Total
	if tot.NetPaidIn != 2080000 || tot.Value != 2345000 || tot.Gain != 265000 || *tot.ReturnBP != 1274 {
		t.Fatalf("%+v %d", tot, *tot.ReturnBP)
	}
}

func TestZeroDenominatorIsNull(t *testing.T) {
	b := investmentBook("2026-01-01", 0)
	b.valuation("titoli", "2026-05-01", 0)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if r.Years[0].ReturnBP != nil || r.Total.ReturnBP != nil {
		t.Fatalf("%+v", r)
	}
	if Returns(b.Data, "corrente", d("2026-11-30")).Years == nil {
		t.Fatal("nil years for a cash account")
	}
}

func TestNetWorthSampling(t *testing.T) {
	if n := len(SampleDates(Period{d("2026-11-01"), d("2026-12-01")})); n != 31 {
		t.Fatalf("31 days: %d", n)
	}
	week := SampleDates(Period{d("2025-12-01"), d("2026-11-30")})
	if week[0].Weekday() != 0 || week[len(week)-1].String() != "2026-11-30" || len(week) != 53 {
		t.Fatalf("weekly: %d points, first %s", len(week), week[0])
	}
	if n := len(SampleDates(Period{d("2024-01-01"), d("2026-12-31")})); n != 36 {
		t.Fatalf("3 years: %d", n)
	}
}

func TestNetWorth(t *testing.T) {
	b := newBook()
	b.Accounts[0].OpeningBalance = 100000
	b.tx("corrente", "2026-11-10", -6412, "spesa")
	b.transfer("corrente", "titoli", "2026-11-20", 40000, 295, "corrente", "titoli", "gestione")
	b.valuation("titoli", "2026-11-25", 41000)
	nw := NetWorth(b.Data, november)
	if nw[0].Value != 100000 || nw[9].Value != 93588 || nw[19].Value != 93293 || nw[29].Value != 94293 {
		t.Fatalf("%v %v %v %v", nw[0], nw[9], nw[19], nw[29])
	}
}

func TestNetWorthParts(t *testing.T) {
	b := newBook()
	b.Accounts[0].OpeningBalance = 100000
	b.transfer("corrente", "titoli", "2026-11-20", 40000, 0, "", "", "")
	nw := NetWorth(b.Data, november)
	last := nw[len(nw)-1]
	if last.Cash != 60000 || last.Investment != 40000 || last.Value != 100000 {
		t.Fatalf("%+v", last)
	}
	vals := AccountValues(b.Data, november)
	for _, v := range vals {
		if v.AccountID == "corrente" && (v.Start != 100000 || v.End != 60000) {
			t.Fatalf("%+v", v)
		}
	}
}

func TestSummariseMonths(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-10-27", 286000, "stipendio")
	b.tx("corrente", "2026-11-27", 290000, "stipendio")
	ms := SummariseMonths(b.Data, Period{d("2026-10-15"), d("2026-11-30")})
	if len(ms) != 2 || ms[0].Start.String() != "2026-10-01" || ms[0].Summary.Income != 286000 || ms[1].Summary.Income != 290000 {
		t.Fatalf("%+v", ms)
	}
}
