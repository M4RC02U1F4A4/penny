// Package report computes Penny's reports from one user's data: income and
// expenses by category net of refunds, the cash flow Sankey, net worth over
// time and investment returns. Everything here is pure: the store loads the
// rows, these functions do the arithmetic.
package report

import (
	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Account is what reports need of an account. Archived accounts are always
// there: they hold money on the dates they held it.
type Account struct {
	ID             string
	Kind           ledger.Kind
	OpeningDate    civil.Date
	OpeningBalance int64
}

// Category is what reports need of a category.
type Category struct {
	ID       string
	ParentID *string
	// SystemKey names a system category (ledger keys), empty otherwise.
	SystemKey string
}

// Txn is a transaction or a transfer leg ("out", "in", "fee").
type Txn struct {
	// ID, MerchantID and Description name a movement in the movements
	// report (its largest one, its merchants).
	ID          string
	MerchantID  *string
	Description string
	// EventID is the budget event the transaction is in, if any.
	EventID    *string
	AccountID  string
	Date       civil.Date
	Amount     int64
	CategoryID *string
	TransferID *string
	Leg        string
	// CapitalFlow is money paid into or taken out of an investment from
	// outside Penny (see paidIn).
	CapitalFlow bool
	// FeeCostAccount makes a transaction of a cash account the management
	// cost of that investment, like the fee of a transfer with it.
	FeeCostAccount *string
	// Recurring marks a transaction posted by an occurrence of a series:
	// a budget's pace does not extrapolate it (issue #135).
	Recurring bool
	// SeriesID is the series that posted it, a leg of a transfer posted by
	// one included (the year review's cost per series, issue #235); the
	// store sets it whenever Recurring is true.
	SeriesID *string
}

// Transfer is what reports need of a transfer.
type Transfer struct {
	ID             string
	From, To       string
	Date           civil.Date
	Amount, Fee    int64
	FeeCostAccount *string
}

// Valuation of an investment account.
type Valuation struct {
	AccountID string
	Date      civil.Date
	Value     int64
}

// Data is all of one user's rows a report reads.
type Data struct {
	Accounts     []Account
	Categories   []Category
	Transactions []Txn
	Transfers    []Transfer
	Valuations   []Valuation
}

// Period is a closed range of days.
type Period struct{ From, To civil.Date }

func (p Period) has(d civil.Date) bool { return d >= p.From && d <= p.To }

func (d Data) kinds() map[string]ledger.Kind {
	k := make(map[string]ledger.Kind, len(d.Accounts))
	for _, a := range d.Accounts {
		k[a.ID] = a.Kind
	}
	return k
}

// managementCosts is the set of transfers whose fee is the management cost
// of an investment (it has a cost account).
func (d Data) managementCosts() map[string]bool {
	m := map[string]bool{}
	for _, tr := range d.Transfers {
		if tr.Fee > 0 && tr.FeeCostAccount != nil {
			m[tr.ID] = true
		}
	}
	return m
}

// counter says whether a transaction is income or expense: a non-transfer
// transaction on a cash account, a capital flow, or the fee leg of a
// transfer between two cash accounts. Other transactions on investment
// accounts are part of their return, and management costs (the fees of
// transfers with an investment, and transactions with a cost account) go
// with the money invested: neither is income or expense.
func (d Data) counter() func(Txn) bool {
	kinds, mgmt := d.kinds(), d.managementCosts()
	return func(t Txn) bool {
		if t.TransferID != nil {
			return t.Leg == "fee" && !mgmt[*t.TransferID]
		}
		if t.FeeCostAccount != nil {
			return false
		}
		return t.CapitalFlow || kinds[t.AccountID] == ledger.Cash
	}
}

// investmentFees is the management costs of the period, as a positive
// amount, whichever account paid them: fees of transfers with an
// investment, and transactions of cash accounts with a cost account (a
// refund of one lowers it).
func investmentFees(d Data, p Period) int64 {
	mgmt := d.managementCosts()
	var total int64
	for _, t := range d.Transactions {
		if !p.has(t.Date) {
			continue
		}
		if (t.TransferID == nil && t.FeeCostAccount != nil) || (t.TransferID != nil && t.Leg == "fee" && mgmt[*t.TransferID]) {
			total -= t.Amount
		}
	}
	return total
}

// invested is the money moved from cash accounts into investments in the
// period, minus what came back, minus the fees investment accounts paid
// (that money went to management costs, not into the investment), plus the
// capital flows (money paid in from outside, counted as income; or taken
// out, counted as expense). Transfer amounts only: fees paid by cash
// accounts are management costs too.
func invested(d Data, p Period, kinds map[string]ledger.Kind) int64 {
	var total int64
	for _, t := range d.Transactions {
		if !p.has(t.Date) {
			continue
		}
		if t.CapitalFlow {
			total += t.Amount
			continue
		}
		if t.TransferID == nil {
			continue
		}
		if kinds[t.AccountID] == ledger.Investment && t.Leg == "fee" {
			total += t.Amount // negative
		}
	}
	for _, tr := range d.Transfers {
		if !p.has(tr.Date) {
			continue
		}
		from, to := kinds[tr.From], kinds[tr.To]
		switch {
		case from == ledger.Cash && to == ledger.Investment:
			total += tr.Amount
		case from == ledger.Investment && to == ledger.Cash:
			total -= tr.Amount
		}
	}
	return total
}
