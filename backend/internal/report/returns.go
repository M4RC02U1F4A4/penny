package report

import (
	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// YearReturn is the return of an investment account in one calendar year
// (the current one up to today).
type YearReturn struct {
	Year       int        `json:"year"`
	From       civil.Date `json:"from"`
	To         civil.Date `json:"to"`
	StartValue int64      `json:"start_value"`
	NetPaidIn  int64      `json:"net_paid_in"`
	EndValue   int64      `json:"end_value"`
	Gain       int64      `json:"gain"`
	ReturnBP   *int       `json:"return_bp"`
	// Fees are the management costs of the year: fees of transfers to and
	// from the account and transactions of cash accounts that name it as
	// their cost account, reported beside the return, never subtracted.
	Fees int64 `json:"fees"`
	// LastValuation is the valuation the end value rests on: the year a
	// gain lands in follows the valuations.
	LastValuation *civil.Date `json:"last_valuation"`
	// Cashback is the part of NetPaidIn that is cashback (issue #118).
	Cashback int64 `json:"cashback"`
}

// TotalReturn is the account's whole life.
type TotalReturn struct {
	NetPaidIn int64 `json:"net_paid_in"`
	Value     int64 `json:"value"`
	Gain      int64 `json:"gain"`
	ReturnBP  *int  `json:"return_bp"`
	Fees      int64 `json:"fees"`
	Cashback  int64 `json:"cashback"`
}

// AccountReturn is the return of one investment account.
type AccountReturn struct {
	AccountID string       `json:"account_id"`
	Years     []YearReturn `json:"years"`
	Total     TotalReturn  `json:"total"`
}

// paidIn: the money that crossed the account's border, through transfers
// or from outside Penny. Transfer legs in and out count, and so does a fee
// the account itself paid (money taken out to pay a cost, so the fee never
// lowers the gain), and so do capital flows (contributions paid in, or
// redemptions paid out, outside Penny). Other transactions on the account
// (dividends, its own fees, taxes) are not paid in: they are the gain.
func paidIn(t Txn) bool { return t.TransferID != nil || t.CapitalFlow }

// Returns computes the yearly returns of an investment account with the
// Modified Dietz method, up to today.
//
// For a period from S to E with CD = E − S + 1 days, each flow F on day d
// weighs (E − d) / CD (flows count from the end of their day), and
//
//	gain   = value at E − value before S − Σ F
//	return = gain / (value before S + Σ F × weight)
//
// The opening balance is money paid in on the opening date, in whichever
// year holds it, held from the start of that day: weight (E − d + 1) / CD.
// The first year starts on the earliest of the opening (when its balance is
// not 0), the account's transactions and its valuations.
func Returns(d Data, accountID string, today civil.Date) AccountReturn {
	for _, h := range histories(d) {
		if h.acc.ID == accountID && h.acc.Kind == ledger.Investment {
			return returnsOf(d, []accountHistory{h}, accountID, today)
		}
	}
	return AccountReturn{AccountID: accountID, Years: []YearReturn{}}
}

// AllAccounts is the account id of the returns of every investment account
// taken together (ReturnsAll).
const AllAccounts = "all"

// ReturnsAll computes the returns of all the investment accounts, archived
// ones included, as one portfolio (issue #120): values add up, money moved
// between two of them cancels out, and each year has its own Modified
// Dietz return on the capital of the whole.
func ReturnsAll(d Data, today civil.Date) AccountReturn {
	var hs []accountHistory
	for _, h := range histories(d) {
		if h.acc.Kind == ledger.Investment {
			hs = append(hs, h)
		}
	}
	return returnsOf(d, hs, AllAccounts, today)
}

// returnsOf computes the returns of the accounts hs taken as one (see
// Returns), under the id given.
func returnsOf(d Data, hs []accountHistory, id string, today civil.Date) AccountReturn {
	out := AccountReturn{AccountID: id, Years: []YearReturn{}}
	if len(hs) == 0 {
		return out
	}
	mine := map[string]bool{}
	flows := make([][]ledger.Flow, len(hs))
	for i, h := range hs {
		mine[h.acc.ID] = true
		for _, f := range h.paidIn {
			if f.Date <= today {
				flows[i] = append(flows[i], f)
			}
		}
	}
	feesIn := func(p Period) int64 {
		var f int64
		for _, tr := range d.Transfers {
			if tr.FeeCostAccount != nil && mine[*tr.FeeCostAccount] && p.has(tr.Date) {
				f += tr.Fee
			}
		}
		for _, t := range d.Transactions {
			if t.TransferID == nil && t.FeeCostAccount != nil && mine[*t.FeeCostAccount] && p.has(t.Date) {
				f -= t.Amount
			}
		}
		return f
	}

	// Cashback paid into the accounts (issue #118): their capital flows in
	// the system category Cashback, a part of the money paid in.
	cashbackCat := map[string]bool{}
	for _, c := range d.Categories {
		if c.SystemKey == ledger.KeyCashback {
			cashbackCat[c.ID] = true
		}
	}
	cashbackIn := func(p Period) int64 {
		var sum int64
		for _, t := range d.Transactions {
			if mine[t.AccountID] && t.CapitalFlow && t.CategoryID != nil && cashbackCat[*t.CategoryID] && p.has(t.Date) && t.Date <= today {
				sum += t.Amount
			}
		}
		return sum
	}

	var start civil.Date
	found := false
	first := func(day civil.Date) {
		if !found || day < start {
			start, found = day, true
		}
	}
	for _, h := range hs {
		if h.acc.OpeningBalance != 0 {
			first(h.acc.OpeningDate)
		}
		for _, f := range h.flows {
			first(f.Date)
		}
		for _, v := range h.vals {
			first(v.Date)
		}
	}
	if !found || start > today {
		return out
	}

	for year := start.Year(); year <= today.Year(); year++ {
		S := max(civil.New(year, 1, 1), start)
		E := min(civil.New(year, 12, 31), today)
		r := dietz(hs, flows, Period{S, E})
		out.Years = append(out.Years, YearReturn{
			Year: year, From: S, To: E, StartValue: r.v0, NetPaidIn: r.paid, EndValue: r.end, Gain: r.gain,
			ReturnBP: r.bp, Fees: feesIn(Period{S, E}), LastValuation: r.last, Cashback: cashbackIn(Period{S, E}),
		})
	}

	total := TotalReturn{Fees: feesIn(Period{start, today}), Cashback: cashbackIn(Period{start, today})}
	for i, h := range hs {
		value, _ := h.value(today)
		total.Value += value
		if h.acc.OpeningDate <= today {
			total.NetPaidIn += h.acc.OpeningBalance
		}
		for _, f := range flows[i] {
			total.NetPaidIn += f.Amount
		}
	}
	total.Gain = total.Value - total.NetPaidIn
	total.ReturnBP = ratioBP(total.Gain, total.NetPaidIn)
	out.Total = total
	return out
}

// dietzResult is the Modified Dietz return of accounts over a period.
type dietzResult struct {
	v0, paid, end, gain int64
	bp                  *int
	last                *civil.Date
}

// dietz computes the return of h over p (see Returns): paidIn are the flows
// that crossed the account's border, and the opening balance is paid in on
// the opening date when that falls in p.
func (h accountHistory) dietz(paidIn []ledger.Flow, p Period) dietzResult {
	return dietz([]accountHistory{h}, [][]ledger.Flow{paidIn}, p)
}

// dietz computes the return of the accounts hs taken as one over p: their
// values add up, and so do their flows (paidIn[i] are those of hs[i]).
func dietz(hs []accountHistory, paidIn [][]ledger.Flow, p Period) dietzResult {
	CD := int64(civil.DaysBetween(p.From, p.To) + 1)
	var r dietzResult
	for _, h := range hs {
		v0, _ := h.value(p.From.AddDays(-1))
		r.v0 += v0
	}
	weighted := mul(r.v0, CD) // V0 × CD + Σ F × days held
	add := func(amount, days int64) {
		r.paid += amount
		weighted.Add(weighted, mul(amount, days))
	}
	for i, h := range hs {
		if h.acc.OpeningBalance != 0 && p.has(h.acc.OpeningDate) {
			add(h.acc.OpeningBalance, int64(civil.DaysBetween(h.acc.OpeningDate, p.To))+1)
		}
		for _, f := range paidIn[i] {
			if p.has(f.Date) {
				add(f.Amount, int64(civil.DaysBetween(f.Date, p.To)))
			}
		}
		end, last := h.value(p.To)
		r.end += end
		if last != nil && (r.last == nil || *last > *r.last) {
			r.last = last
		}
	}
	r.gain = r.end - r.v0 - r.paid
	r.bp = ratioBPBig(mul(r.gain, CD), weighted)
	return r
}
