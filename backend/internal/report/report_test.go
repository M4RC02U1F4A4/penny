package report

import (
	"fmt"
	"math"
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
		{ID: "abbonamenti"}, {ID: "stipendio"}, {ID: "banca"},
		{ID: "investimenti"}, {ID: "gestione", ParentID: s("investimenti")},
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

// capital adds a capital flow: money paid into (or taken out of) an
// investment from outside.
func (b *book) capital(account, date string, amount int64, category string) {
	b.tx(account, date, amount, category)
	b.Transactions[len(b.Transactions)-1].CapitalFlow = true
}

// cost adds a transaction of a cash account that is the management cost
// of an investment, as the store files it.
func (b *book) cost(account, investment, date string, amount int64) {
	b.tx(account, date, amount, "gestione")
	b.Transactions[len(b.Transactions)-1].FeeCostAccount = s(investment)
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

// A fee between two cash accounts is an expense in its category; a
// management cost (a fee with an investment) is not an expense: it goes
// with the money invested.
func TestManagementCostsAreNotExpenses(t *testing.T) {
	b := newBook()
	b.transfer("corrente", "titoli", "2026-11-27", 40000, 295, "corrente", "titoli", "gestione")
	b.transfer("corrente", "carta", "2026-11-28", 5000, 150, "corrente", "", "banca")
	b.transfer("corrente", "carta", "2026-11-29", 5000, 100, "corrente", "", "")
	rows := Categories(b.Data, november, "")
	if len(rows) != 2 || rowOf(rows, "banca").Net != -150 || rowOf(rows, "").Net != -100 {
		t.Fatalf("%+v", rows)
	}
	for l := range Leaves(b.Data, november) {
		if l.Parent == "investimenti" {
			t.Fatalf("management cost among the leaves: %+v", l)
		}
	}
	sum := Summarise(b.Data, november)
	if sum.Expenses != 250 || sum.Invested != 40000 || sum.InvestmentFees != 295 || sum.PutAside != -250 || sum.LeftOver != -250-40000-295 {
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
	if sum.Invested != 9800 || sum.Expenses != 0 || sum.InvestmentFees != 200 || sum.LeftOver != -10000 {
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
	if sum.Income-sum.Expenses-sum.Invested-sum.InvestmentFees != sum.LeftOver || sum.PutAside != sum.Income-sum.Expenses {
		t.Fatalf("%+v", sum)
	}
	if *sum.PutAsideBP != 9776 { // (286000 − 6412) / 286000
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

func TestInvestmentsBranch(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.tx("corrente", "2026-11-05", -20000, "spesa")
	b.transfer("corrente", "titoli", "2026-11-20", 30000, 500, "corrente", "titoli", "gestione")
	sk := Cashflow(b.Data, november)
	inv, versato, fees := nodeBy(sk, "investments"), nodeBy(sk, "invested"), nodeBy(sk, "investment_fees")
	if inv == nil || inv.Value != 30500 || inv.Column != 3 || inv.Kind != NodeInvestments {
		t.Fatalf("investments %+v", sk.Nodes)
	}
	if versato == nil || versato.Value != 30000 || versato.Column != 4 || fees == nil || fees.Value != 500 || fees.Column != 4 {
		t.Fatalf("children %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "left_over"); n == nil || n.Value != 100000-20000-30500 {
		t.Fatalf("left over %+v", sk.Nodes)
	}
	if nodeBy(sk, "group:investimenti") != nil {
		t.Fatal("management costs among the expense groups")
	}

	// Only management costs, with a net withdrawal: Investimenti carries
	// the fees alone, without column 4.
	b = newBook()
	b.tx("corrente", "2026-11-27", 100000, "stipendio")
	b.transfer("titoli", "corrente", "2026-11-20", 50000, 300, "corrente", "titoli", "gestione")
	sk = Cashflow(b.Data, november)
	if n := nodeBy(sk, "investments"); n == nil || n.Value != 300 || nodeBy(sk, "invested") != nil || nodeBy(sk, "investment_fees") != nil {
		t.Fatalf("fees only %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "from_investments"); n == nil || n.Value != 50000 {
		t.Fatalf("withdrawal %+v", sk.Nodes)
	}
}

// TestEveryNodeBalances builds seeded random invented ledgers and checks
// that, for every node, what comes in equals what goes out, with every link
// positive.
func TestEveryNodeBalances(t *testing.T) {
	cats := []string{"", "cibo", "spesa", "ristoranti", "abbonamenti", "stipendio", "banca"}
	kind := map[string]ledger.Kind{"corrente": ledger.Cash, "carta": ledger.Cash, "titoli": ledger.Investment, "pensione": ledger.Investment}
	accounts := []string{"corrente", "carta", "titoli", "pensione"}
	for seed := range 200 {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		b := newBook()
		for range 40 {
			day := fmt.Sprintf("2026-11-%02d", 1+r.IntN(30))
			switch r.IntN(5) {
			case 0:
				b.tx("corrente", day, int64(r.IntN(300000)), cats[r.IntN(len(cats))])
			case 1, 2:
				b.tx(accounts[r.IntN(2)], day, -int64(1+r.IntN(50000)), cats[r.IntN(len(cats))])
			case 3:
				if r.IntN(2) == 0 {
					b.capital(accounts[2+r.IntN(2)], day, int64(r.IntN(60000))-20000, cats[r.IntN(len(cats))])
				} else {
					b.cost(accounts[r.IntN(2)], accounts[2+r.IntN(2)], day, -int64(1+r.IntN(3000)))
				}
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
				// whose cost the fee is, as the store decides it
				cost, feeCategory := "", cats[r.IntN(len(cats))]
				if side, key, _ := ledger.FeeCost(kind[from], kind[to], nil); key != "" {
					cost, feeCategory = to, "gestione"
					if *side == ledger.From {
						cost = from
					}
				}
				b.transfer(from, to, day, int64(1+r.IntN(80000)), fee, payer, cost, feeCategory)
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

// Issue #30: a flow before the opening date does not turn the opening
// balance into gain.
func TestOpeningAfterFirstFlowIsPaidIn(t *testing.T) {
	b := investmentBook("2026-01-01", 500000)
	b.transfer("corrente", "titoli", "2025-06-01", 100000, 0, "", "", "")
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	y25, y26 := yearOf(r, 2025), yearOf(r, 2026)
	if y25.NetPaidIn != 100000 || y25.Gain != 0 {
		t.Fatalf("2025 %+v", y25)
	}
	if y26.StartValue != 100000 || y26.NetPaidIn != 500000 || y26.Gain != 0 || *y26.ReturnBP != 0 {
		t.Fatalf("2026 %+v", y26)
	}
	var gains, paid int64
	for _, y := range r.Years {
		gains += y.Gain
		paid += y.NetPaidIn
	}
	if r.Total.NetPaidIn != paid || r.Total.Gain != gains {
		t.Fatalf("years paid %d gain %d, total %+v", paid, gains, r.Total)
	}
}

// Issue #30: an opening balance of 0 does not start the first year.
func TestZeroOpeningDoesNotStartFirstYear(t *testing.T) {
	b := investmentBook("2024-01-01", 0)
	b.transfer("corrente", "titoli", "2025-06-01", 100000, 0, "", "", "")
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if len(r.Years) != 2 || r.Years[0].Year != 2025 || r.Years[0].From.String() != "2025-06-01" {
		t.Fatalf("%+v", r.Years)
	}
}

// Issue #30: an opening balance in the middle of a period weighs from its
// date, like any money paid in.
func TestOpeningInsidePeriodWeighsFromItsDate(t *testing.T) {
	b := investmentBook("2026-11-16", 100000)
	b.valuation("titoli", "2026-11-30", 101500)
	var v AccountValue
	for _, x := range AccountValues(b.Data, november) {
		if x.AccountID == "titoli" {
			v = x
		}
	}
	// 1.000 held for 15 of the 30 days: 15 on 500 average capital is 3%.
	if v.ChangeBP == nil || *v.ChangeBP != 300 {
		t.Fatalf("%+v", v)
	}
}

// Issue #79: the indexed value of an account is ledger.Value's.
func TestIndexedValueMatchesLedger(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 79))
	base := d("2025-01-01")
	for round := range 200 {
		kind := ledger.Cash
		if round%2 == 1 {
			kind = ledger.Investment
		}
		acc := Account{ID: "conto", Kind: kind, OpeningDate: base.AddDays(r.IntN(60)), OpeningBalance: int64(r.IntN(100000))}
		data := Data{Accounts: []Account{acc}}
		var flows []ledger.Flow
		var vals []ledger.Valuation
		for range r.IntN(30) {
			f := ledger.Flow{Date: base.AddDays(r.IntN(120) - 10), Amount: int64(r.IntN(20000) - 10000)}
			flows = append(flows, f)
			data.Transactions = append(data.Transactions, Txn{AccountID: "conto", Date: f.Date, Amount: f.Amount})
		}
		used := map[civil.Date]bool{}
		for range r.IntN(5) {
			v := ledger.Valuation{Date: base.AddDays(r.IntN(120)), Value: int64(r.IntN(200000))}
			if !used[v.Date] {
				used[v.Date] = true
				vals = append(vals, v)
				data.Valuations = append(data.Valuations, Valuation{AccountID: "conto", Date: v.Date, Value: v.Value})
			}
		}
		h := histories(data)[0]
		la := ledger.Account{Kind: acc.Kind, OpeningDate: acc.OpeningDate, OpeningBalance: acc.OpeningBalance}
		for day := base.AddDays(-15); day <= base.AddDays(130); day = day.AddDays(1) {
			got, gotLast := h.value(day)
			want, wantLast := ledger.Value(la, vals, flows, day)
			if got != want || (gotLast == nil) != (wantLast == nil) || (gotLast != nil && *gotLast != *wantLast) {
				t.Fatalf("round %d, %s: %d %v, want %d %v", round, day, got, gotLast, want, wantLast)
			}
		}
	}
}

// Issue #75: products of large values do not wrap around.
func TestLargeValuesDoNotOverflow(t *testing.T) {
	b := investmentBook("2025-01-01", 0)
	for range 30000 {
		b.tx("titoli", "2025-06-01", ledger.MaxAmount, "")
	}
	y := yearOf(Returns(b.Data, "titoli", d("2026-11-30")), 2026)
	if y.ReturnBP == nil || *y.ReturnBP != 0 {
		t.Fatalf("%+v", y)
	}
}

// Issue #75: exact rounding, half away from zero, within the int range.
func TestRatioRounding(t *testing.T) {
	cases := []struct {
		num, den int64
		want     int
	}{
		{1, 20000, 1}, {-1, 20000, -1}, {1, 20001, 0}, {-1, 20001, 0}, {3, 20000, 2},
		{123456789012345, 1, 1234567890123450000},
		{math.MaxInt64, 1, math.MaxInt}, {math.MinInt64, 1, math.MinInt},
	}
	for _, c := range cases {
		if got := ratioBP(c.num, c.den); got == nil || *got != c.want {
			t.Errorf("%d/%d: %v, want %d", c.num, c.den, got, c.want)
		}
	}
	if ratioBP(1, 0) != nil {
		t.Error("zero denominator")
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

// Issue #17: each account's change over a period.
func TestAccountChange(t *testing.T) {
	b := newBook()
	b.Accounts[0].OpeningBalance = 1000000 // corrente
	b.tx("corrente", "2026-11-10", 3200, "stipendio")
	b.tx("carta", "2026-10-05", -27800, "spesa")
	b.tx("carta", "2026-11-12", -3418, "spesa")
	// titoli: worth 10.000 before the period, 5.000 paid in on its last
	// day: only the 180 on top is growth.
	b.Valuations = append(b.Valuations, Valuation{AccountID: "titoli", Date: d("2026-10-31"), Value: 1000000},
		Valuation{AccountID: "titoli", Date: d("2026-11-20"), Value: 1018000})
	b.transfer("corrente", "titoli", "2026-11-30", 500000, 0, "", "", "")
	got := map[string]AccountValue{}
	for _, v := range AccountValues(b.Data, november) {
		got[v.AccountID] = v
	}
	bp := func(id string) any {
		if got[id].ChangeBP == nil {
			return nil
		}
		return *got[id].ChangeBP
	}
	// corrente: 10.000 + 32 − 5.000 (the transfer is money that left the
	// account): down 49,68%
	if v := got["corrente"]; v.Start != 1000000 || v.End != 503200 || bp("corrente") != -4968 {
		t.Errorf("corrente %+v %v", v, bp("corrente"))
	}
	// carta: the debt grew from 278 to 312,18: down 12,3%
	if bp("carta") != -1229 {
		t.Errorf("carta %v", bp("carta"))
	}
	if v := got["titoli"]; v.End != 1518000 || bp("titoli") != 180 {
		t.Errorf("titoli %+v %v", v, bp("titoli"))
	}
	// pensione: nothing to compare with
	if bp("pensione") != nil {
		t.Errorf("pensione %v", bp("pensione"))
	}
}

func TestCapitalFlowIsPaidIn(t *testing.T) {
	// The same year as TestModifiedDietz, with the deposit coming from
	// outside instead of a transfer: same paid in, same gain, same return.
	b := investmentBook("2024-12-31", 1000000)
	b.valuation("titoli", "2024-12-31", 1000000)
	b.capital("titoli", "2025-07-01", 100000, "stipendio")
	b.valuation("titoli", "2025-12-31", 1150000)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	y := yearOf(r, 2025)
	if y.StartValue != 1000000 || y.NetPaidIn != 100000 || y.EndValue != 1150000 || y.Gain != 50000 || *y.ReturnBP != 476 {
		t.Fatalf("%+v %d", y, *y.ReturnBP)
	}
	if r.Total.NetPaidIn != 1100000 || r.Total.Gain != 50000 {
		t.Fatalf("total %+v", r.Total)
	}

	// The same movement without the mark is gain.
	b.Transactions[len(b.Transactions)-1].CapitalFlow = false
	if y := yearOf(Returns(b.Data, "titoli", d("2026-11-30")), 2025); y.NetPaidIn != 0 || y.Gain != 150000 {
		t.Fatalf("not a capital flow %+v", y)
	}
}

func TestCapitalFlowOutIsTakenOut(t *testing.T) {
	b := investmentBook("2026-01-01", 1000000)
	b.capital("titoli", "2026-04-01", 100000, "stipendio")
	b.capital("titoli", "2026-09-01", -300000, "banca")
	b.valuation("titoli", "2026-11-30", 830000)
	y := Returns(b.Data, "titoli", d("2026-11-30")).Years[0]
	if y.NetPaidIn != 1000000+100000-300000 || y.EndValue != 830000 || y.Gain != 30000 {
		t.Fatalf("%+v", y)
	}
}

func TestCapitalFlowInReports(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 200000, "stipendio")
	b.tx("corrente", "2026-11-05", -50000, "spesa")
	b.capital("pensione", "2026-11-10", 30000, "stipendio")
	b.tx("pensione", "2026-11-15", 1000, "") // a return, not income
	sum := Summarise(b.Data, november)
	if sum.Income != 230000 || sum.Expenses != 50000 || sum.Invested != 30000 || sum.LeftOver != 150000 {
		t.Fatalf("%+v", sum)
	}
	sk := Cashflow(b.Data, november)
	if n := nodeBy(sk, "in:stipendio"); n == nil || n.Value != 230000 {
		t.Fatalf("income %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "investments"); n == nil || n.Value != 30000 {
		t.Fatalf("investments %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "left_over"); n == nil || n.Value != 150000 {
		t.Fatalf("left over %+v", sk.Nodes)
	}

	// Taken out outside Penny: from investments to an expense, left over
	// as before.
	b = newBook()
	b.tx("corrente", "2026-11-27", 200000, "stipendio")
	b.capital("pensione", "2026-11-10", -80000, "banca")
	sum = Summarise(b.Data, november)
	if sum.Income != 200000 || sum.Expenses != 80000 || sum.Invested != -80000 || sum.LeftOver != 200000 {
		t.Fatalf("%+v", sum)
	}
	sk = Cashflow(b.Data, november)
	if n := nodeBy(sk, "from_investments"); n == nil || n.Value != 80000 {
		t.Fatalf("from investments %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "group:banca"); n == nil || n.Value != 80000 {
		t.Fatalf("expense %+v", sk.Nodes)
	}
	if n := nodeBy(sk, "left_over"); n == nil || n.Value != 200000 {
		t.Fatalf("left over %+v", sk.Nodes)
	}
}

func TestCostOnCashAccountIsManagementCost(t *testing.T) {
	b := newBook()
	b.tx("corrente", "2026-11-27", 200000, "stipendio")
	b.tx("corrente", "2026-11-05", -50000, "spesa")
	b.transfer("corrente", "titoli", "2026-11-20", 30000, 500, "corrente", "titoli", "gestione")
	b.cost("corrente", "titoli", "2026-11-28", -3420)
	sum := Summarise(b.Data, november)
	if sum.Expenses != 50000 || sum.InvestmentFees != 500+3420 || sum.Invested != 30000 || sum.LeftOver != 200000-50000-30000-3920 {
		t.Fatalf("%+v", sum)
	}
	if rowOf(Categories(b.Data, november, ""), "gestione").Net != 0 {
		t.Fatal("management cost among the categories")
	}
	sk := Cashflow(b.Data, november)
	if n := nodeBy(sk, "investment_fees"); n == nil || n.Value != 3920 {
		t.Fatalf("%+v", sk.Nodes)
	}
}

func TestCostOnCashAccountInFees(t *testing.T) {
	b := investmentBook("2026-01-01", 100000)
	b.valuation("titoli", "2026-11-30", 104000)
	b.cost("corrente", "titoli", "2026-03-31", -3420)
	b.cost("corrente", "pensione", "2026-03-31", -999)
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if y := r.Years[0]; y.Fees != 3420 || y.Gain != 4000 || y.NetPaidIn != 100000 {
		t.Fatalf("%+v", y)
	}
	if r.Total.Fees != 3420 || r.Total.Gain != 4000 {
		t.Fatalf("%+v", r.Total)
	}
}

func TestCashbackPartOfPaidIn(t *testing.T) {
	b := investmentBook("2026-01-01", 0)
	b.Categories = append(b.Categories, Category{ID: "cb", SystemKey: ledger.KeyCashback})
	b.transfer("corrente", "titoli", "2026-02-01", 150000, 0, "", "", "")
	b.capital("titoli", "2026-03-01", 1240, "cb")
	b.capital("titoli", "2026-04-01", 5000, "stipendio") // a contribution, not cashback
	r := Returns(b.Data, "titoli", d("2026-11-30"))
	if r.Total.NetPaidIn != 156240 || r.Total.Cashback != 1240 || r.Years[0].Cashback != 1240 {
		t.Fatalf("%+v %+v", r.Total, r.Years[0])
	}
}

// TestReturnsAll: all investment accounts as one portfolio; money moved
// between two of them cancels out (issue #120).
func TestReturnsAll(t *testing.T) {
	b := investmentBook("2024-12-31", 1000000)
	b.valuation("titoli", "2024-12-31", 1000000)
	b.transfer("corrente", "titoli", "2025-07-01", 100000, 0, "", "", "")
	b.transfer("titoli", "pensione", "2025-09-01", 50000, 0, "", "", "")
	b.valuation("titoli", "2025-12-31", 1100000)
	b.valuation("pensione", "2025-12-31", 50000)
	all := ReturnsAll(b.Data, d("2026-11-30"))
	y := yearOf(all, 2025)
	if all.AccountID != AllAccounts || y.StartValue != 1000000 || y.NetPaidIn != 100000 || y.EndValue != 1150000 || y.Gain != 50000 || *y.ReturnBP != 476 {
		t.Fatalf("%+v %v", y, y.ReturnBP)
	}
	if all.Total.NetPaidIn != 1100000 || all.Total.Value != 1150000 || all.Total.Gain != 50000 {
		t.Fatalf("total %+v", all.Total)
	}
}

// Issue #212: a valuation dated before the opening date. Opened on
// 2026-12-01 with 50.000,00; valued 45.000,00 on 2025-12-31. 2025 gains the
// valuation (nothing was paid in); 2026 starts from it, is paid the opening
// balance and ends at 95.000,00, so it gains nothing.
func TestValuationBeforeOpening(t *testing.T) {
	b := investmentBook("2026-12-01", 5000000)
	b.valuation("titoli", "2025-12-31", 4500000)
	today := d("2026-12-13")
	r := Returns(b.Data, "titoli", today)
	if len(r.Years) != 2 {
		t.Fatalf("years %+v", r.Years)
	}
	y25, y26 := yearOf(r, 2025), yearOf(r, 2026)
	if y25.From.String() != "2025-12-31" || y25.StartValue != 0 || y25.NetPaidIn != 0 || y25.EndValue != 4500000 || y25.Gain != 4500000 || y25.ReturnBP != nil {
		t.Fatalf("2025 %+v", y25)
	}
	if y26.StartValue != 4500000 || y26.NetPaidIn != 5000000 || y26.EndValue != 9500000 || y26.Gain != 0 || y26.ReturnBP == nil || *y26.ReturnBP != 0 {
		t.Fatalf("2026 %+v", y26)
	}
	if r.Total.Value != 9500000 || r.Total.NetPaidIn != 5000000 || r.Total.Gain != 4500000 {
		t.Fatalf("total %+v", r.Total)
	}
	nw := NetWorth(b.Data, Period{d("2026-11-30"), today})
	if nw[0].Investment != 4500000 || nw[len(nw)-1].Investment != 9500000 {
		t.Fatalf("net worth %+v %+v", nw[0], nw[len(nw)-1])
	}
	for _, v := range AccountValues(b.Data, Period{d("2026-12-01"), today}) {
		if v.AccountID == "titoli" && (v.Start != 4500000 || v.End != 9500000 || v.ChangeBP == nil || *v.ChangeBP != 0) {
			t.Fatalf("account value %+v", v)
		}
	}
}

// Issue #214: a month whose only investment movement is a refund of a
// management cost: the money that came back flows in beside the income,
// and what leaves the total is what came into it.
func TestRefundedManagementCostBalances(t *testing.T) {
	for _, c := range []struct{ salary, spent, leftOver int64 }{{0, 0, 1500}, {100000, 20000, 81500}} {
		salary := c.salary
		b := newBook()
		if salary > 0 {
			b.tx("corrente", "2026-11-27", salary, "stipendio")
			b.tx("corrente", "2026-11-05", -c.spent, "spesa")
		}
		b.cost("corrente", "titoli", "2026-11-10", 1500)
		sk := Cashflow(b.Data, november)
		var in, out int64
		for _, l := range sk.Links {
			if l.Value <= 0 {
				t.Fatalf("salary %d: link %+v", salary, l)
			}
			if l.Target == "total" {
				in += l.Value
			}
			if l.Source == "total" {
				out += l.Value
			}
		}
		total := nodeBy(sk, "total")
		if total == nil || in != total.Value || out != total.Value {
			t.Fatalf("salary %d: in %d out %d total %+v", salary, in, out, total)
		}
		if n := nodeBy(sk, "from_investments"); n == nil || n.Value != 1500 {
			t.Fatalf("salary %d: from investments %+v", salary, sk.Nodes)
		}
		if nodeBy(sk, "investments") != nil {
			t.Fatalf("salary %d: investments %+v", salary, sk.Nodes)
		}
		if n := nodeBy(sk, "left_over"); n == nil || n.Value != c.leftOver {
			t.Fatalf("salary %d: left over %+v", salary, sk.Nodes)
		}
	}
}
