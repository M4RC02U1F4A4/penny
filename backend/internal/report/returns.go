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
	out := AccountReturn{AccountID: accountID, Years: []YearReturn{}}
	var h *accountHistory
	for _, x := range histories(d) {
		if x.acc.ID == accountID {
			h = &x
		}
	}
	if h == nil || h.acc.Kind != ledger.Investment {
		return out
	}
	var flows []ledger.Flow
	for _, f := range h.paidIn {
		if f.Date <= today {
			flows = append(flows, f)
		}
	}
	feesIn := func(p Period) int64 {
		var f int64
		for _, tr := range d.Transfers {
			if tr.FeeCostAccount != nil && *tr.FeeCostAccount == accountID && p.has(tr.Date) {
				f += tr.Fee
			}
		}
		for _, t := range d.Transactions {
			if t.TransferID == nil && t.FeeCostAccount != nil && *t.FeeCostAccount == accountID && p.has(t.Date) {
				f -= t.Amount
			}
		}
		return f
	}

	// Cashback paid into the account (issue #118): its capital flows in the
	// system category Cashback, a part of the money paid in.
	cashbackCat := map[string]bool{}
	for _, c := range d.Categories {
		if c.SystemKey == ledger.KeyCashback {
			cashbackCat[c.ID] = true
		}
	}
	cashbackIn := func(p Period) int64 {
		var sum int64
		for _, t := range d.Transactions {
			if t.AccountID == accountID && t.CapitalFlow && t.CategoryID != nil && cashbackCat[*t.CategoryID] && p.has(t.Date) && t.Date <= today {
				sum += t.Amount
			}
		}
		return sum
	}

	start, found := h.acc.OpeningDate, h.acc.OpeningBalance != 0
	first := func(day civil.Date) {
		if !found || day < start {
			start, found = day, true
		}
	}
	for _, f := range h.flows {
		first(f.Date)
	}
	for _, v := range h.vals {
		first(v.Date)
	}
	if start > today {
		return out
	}

	for year := start.Year(); year <= today.Year(); year++ {
		S := max(civil.New(year, 1, 1), start)
		E := min(civil.New(year, 12, 31), today)
		r := h.dietz(flows, Period{S, E})
		out.Years = append(out.Years, YearReturn{
			Year: year, From: S, To: E, StartValue: r.v0, NetPaidIn: r.paid, EndValue: r.end, Gain: r.gain,
			ReturnBP: r.bp, Fees: feesIn(Period{S, E}), LastValuation: r.last, Cashback: cashbackIn(Period{S, E}),
		})
	}

	value, _ := h.value(today)
	total := TotalReturn{Value: value, Fees: feesIn(Period{start, today}), Cashback: cashbackIn(Period{start, today})}
	if h.acc.OpeningDate <= today {
		total.NetPaidIn = h.acc.OpeningBalance
	}
	for _, f := range flows {
		total.NetPaidIn += f.Amount
	}
	total.Gain = total.Value - total.NetPaidIn
	total.ReturnBP = ratioBP(total.Gain, total.NetPaidIn)
	out.Total = total
	return out
}

// dietzResult is the Modified Dietz return of an account over a period.
type dietzResult struct {
	v0, paid, end, gain int64
	bp                  *int
	last                *civil.Date
}

// dietz computes the return of h over p (see Returns): paidIn are the flows
// that crossed the account's border, and the opening balance is paid in on
// the opening date when that falls in p.
func (h accountHistory) dietz(paidIn []ledger.Flow, p Period) dietzResult {
	CD := int64(civil.DaysBetween(p.From, p.To) + 1)
	var r dietzResult
	r.v0, _ = h.value(p.From.AddDays(-1))
	weighted := mul(r.v0, CD) // V0 × CD + Σ F × days held
	add := func(amount, days int64) {
		r.paid += amount
		weighted.Add(weighted, mul(amount, days))
	}
	if h.acc.OpeningBalance != 0 && p.has(h.acc.OpeningDate) {
		add(h.acc.OpeningBalance, int64(civil.DaysBetween(h.acc.OpeningDate, p.To))+1)
	}
	for _, f := range paidIn {
		if p.has(f.Date) {
			add(f.Amount, int64(civil.DaysBetween(f.Date, p.To)))
		}
	}
	r.end, r.last = h.value(p.To)
	r.gain = r.end - r.v0 - r.paid
	r.bp = ratioBPBig(mul(r.gain, CD), weighted)
	return r
}
