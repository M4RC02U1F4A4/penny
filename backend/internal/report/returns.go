package report

import (
	"math/big"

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
	// from the account, reported beside the return, never subtracted.
	Fees int64 `json:"fees"`
	// LastValuation is the valuation the end value rests on: the year a
	// gain lands in follows the valuations.
	LastValuation *civil.Date `json:"last_valuation"`
}

// TotalReturn is the account's whole life.
type TotalReturn struct {
	NetPaidIn int64 `json:"net_paid_in"`
	Value     int64 `json:"value"`
	Gain      int64 `json:"gain"`
	ReturnBP  *int  `json:"return_bp"`
	Fees      int64 `json:"fees"`
}

// AccountReturn is the return of one investment account.
type AccountReturn struct {
	AccountID string       `json:"account_id"`
	Years     []YearReturn `json:"years"`
	Total     TotalReturn  `json:"total"`
}

// paidIn: the money that crossed the account's border through transfers.
// Transfer legs in and out count, and so does a fee the account itself
// paid (money taken out to pay a cost, so the fee never lowers the gain).
// Transactions on the account (dividends, its own fees, taxes) are not
// paid in: they are the gain.
func paidIn(t Txn) bool { return t.TransferID != nil }

// Returns computes the yearly returns of an investment account with the
// Modified Dietz method, up to today.
//
// For a period from S to E with CD = E − S + 1 days, each flow F on day d
// weighs (E − d) / CD (flows count from the end of their day), and
//
//	gain   = value at E − value before S − Σ F
//	return = gain / (value before S + Σ F × weight)
//
// The first year starts on the account's opening (or its first flow or
// valuation if earlier); its opening balance is money paid in at the start,
// with full weight.
func Returns(d Data, accountID string, today civil.Date) AccountReturn {
	out := AccountReturn{AccountID: accountID, Years: []YearReturn{}}
	var h *accountHistory
	for _, x := range histories(d) {
		if x.acc.ID == accountID {
			x := x
			h = &x
		}
	}
	if h == nil || h.acc.Kind != ledger.Investment {
		return out
	}
	var flows []ledger.Flow
	for _, t := range d.Transactions {
		if t.AccountID == accountID && paidIn(t) && t.Date <= today {
			flows = append(flows, ledger.Flow{Date: t.Date, Amount: t.Amount})
		}
	}
	feesIn := func(p Period) int64 {
		var f int64
		for _, tr := range d.Transfers {
			if tr.FeeCostAccount != nil && *tr.FeeCostAccount == accountID && p.has(tr.Date) {
				f += tr.Fee
			}
		}
		return f
	}

	start := h.acc.OpeningDate
	for _, f := range flows {
		start = min(start, f.Date)
	}
	for _, v := range h.vals {
		start = min(start, v.Date)
	}
	if start > today {
		return out
	}

	for year := start.Year(); year <= today.Year(); year++ {
		S := max(civil.New(year, 1, 1), start)
		E := min(civil.New(year, 12, 31), today)
		CD := int64(civil.DaysBetween(S, E) + 1)
		first := year == start.Year()

		var v0 int64
		var paid int64
		weighted := new(big.Int) // Σ F × (E − d), and V0 × CD
		if first {
			// The opening balance: paid in at the start, full weight.
			if h.acc.OpeningDate <= E {
				paid += h.acc.OpeningBalance
				weighted.Add(weighted, big.NewInt(h.acc.OpeningBalance*CD))
			}
		} else {
			v0, _ = h.value(S.AddDays(-1))
			weighted.Add(weighted, big.NewInt(v0*CD))
		}
		for _, f := range flows {
			if f.Date < S || f.Date > E {
				continue
			}
			paid += f.Amount
			weighted.Add(weighted, big.NewInt(f.Amount*int64(civil.DaysBetween(f.Date, E))))
		}
		end, last := h.value(E)
		gain := end - v0 - paid
		num := new(big.Int).Mul(big.NewInt(gain), big.NewInt(CD))
		out.Years = append(out.Years, YearReturn{
			Year: year, From: S, To: E, StartValue: v0, NetPaidIn: paid, EndValue: end, Gain: gain,
			ReturnBP: ratioBPBig(num, weighted), Fees: feesIn(Period{S, E}), LastValuation: last,
		})
	}

	value, _ := h.value(today)
	total := TotalReturn{Value: value, Fees: feesIn(Period{start, today})}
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
