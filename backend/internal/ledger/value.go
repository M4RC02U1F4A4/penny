// Package ledger holds the rules of money on accounts: balances, values of
// investments, and how a transfer turns into legs. Everything here is pure:
// no database, no clock.
package ledger

import "github.com/M4RC02U1F4A4/penny/backend/internal/civil"

// Kind of account.
type Kind string

const (
	Cash       Kind = "cash"
	Investment Kind = "investment"
)

// Subtypes per kind; they change icons and grouping, never behaviour.
var Subtypes = map[Kind][]string{
	Cash:       {"current", "credit_card", "cash", "savings"},
	Investment: {"brokerage", "pension", "deposit", "other"},
}

// ValidSubtype reports whether s is a subtype of k.
func ValidSubtype(k Kind, s string) bool {
	for _, x := range Subtypes[k] {
		if x == s {
			return true
		}
	}
	return false
}

// MaxAmount bounds every amount (10 billion euro in cents), so that sums and
// the products of the return calculation stay inside int64.
const MaxAmount int64 = 1_000_000_000_000

// MaxCashbackBP is the largest cashback rate, 100 % in basis points.
const MaxCashbackBP = 10000

// ValidAmount reports whether a amount is inside ±MaxAmount.
func ValidAmount(a int64) bool { return a >= -MaxAmount && a <= MaxAmount }

// Account is what the value of an account depends on.
type Account struct {
	Kind           Kind
	OpeningDate    civil.Date
	OpeningBalance int64
}

// Flow is money entering (positive) or leaving (negative) an account on a
// date: a transaction or a transfer leg.
type Flow struct {
	Date   civil.Date
	Amount int64
}

// Valuation is the value of an investment at the end of a day, flows of
// that day included.
type Valuation struct {
	Date  civil.Date
	Value int64
}

// Value is the account's value at the end of day on, and the date of the
// valuation it rests on (nil when none).
//
// A cash account holds its opening balance plus its flows. An investment
// holds its latest valuation on or before the day plus the flows dated after
// that valuation, so a deposit shows at once and the next valuation sets the
// value to what it really is; before its first valuation it holds the
// opening balance plus its flows. Nothing is held before the opening date
// but the flows dated before it, if any.
//
// The opening balance is money that enters on the opening date (issue
// #212): a valuation on or after that date already holds it, while a value
// resting on a valuation dated before it adds it from the opening date on,
// like a flow of that day.
func Value(acc Account, vals []Valuation, flows []Flow, on civil.Date) (int64, *civil.Date) {
	var last *Valuation
	if acc.Kind == Investment {
		for i := range vals {
			v := &vals[i]
			if v.Date <= on && (last == nil || v.Date > last.Date) {
				last = v
			}
		}
	}
	flowsUpTo := func(day civil.Date) int64 {
		var total int64
		for _, f := range flows {
			if f.Date <= day {
				total += f.Amount
			}
		}
		return total
	}
	return ValueOn(acc, last, flowsUpTo, on)
}

// ValueOn is Value for a caller that has already found the valuation the
// value rests on (last: the latest one on or before on, nil when none or
// for a cash account) and can total the flows dated on or before a day
// (flowsUpTo): the one rule behind balances, net worth and returns.
func ValueOn(acc Account, last *Valuation, flowsUpTo func(civil.Date) int64, on civil.Date) (int64, *civil.Date) {
	opening := int64(0)
	if on >= acc.OpeningDate {
		opening = acc.OpeningBalance
	}
	if last == nil {
		return opening + flowsUpTo(on), nil
	}
	total := last.Value + flowsUpTo(on) - flowsUpTo(last.Date)
	if last.Date < acc.OpeningDate {
		total += opening
	}
	date := last.Date
	return total, &date
}
