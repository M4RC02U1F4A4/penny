package ledger

import "errors"

// Side of a transfer.
type Side int

const (
	From Side = iota
	To
)

// Errors of the transfer rules, each one a stable code of the API.
var (
	ErrSameAccount         = errors.New("transfer_same_account")
	ErrFeeCostNotChangable = errors.New("fee_cost_not_changeable")
)

// System category keys, as the store knows them: Investimenti and its
// subcategory Spese di gestione.
const (
	KeyInvestments    = "investments"
	KeyInvestmentFees = "investment_fees"
)

// FeeCost says whose cost a transfer fee is, from the kinds of the two
// accounts (design, "Transfers"):
//
//   - an investment and a cash account, either way: a management cost of
//     the investment, in the system category investment_fees;
//   - two cash accounts: an ordinary expense, no cost account and no
//     system category: the transfer names its category, or none;
//   - two investments: a management cost of the receiving one, or of the
//     side override names (the only case it can be changed).
//
// cost is nil, and systemKey empty, when the fee is nobody's management
// cost.
func FeeCost(from, to Kind, override *Side) (cost *Side, systemKey string, err error) {
	side := func(s Side) *Side { return &s }
	switch {
	case from == Cash && to == Cash:
		if override != nil {
			return nil, "", ErrFeeCostNotChangable
		}
		return nil, "", nil
	case from == Investment && to == Investment:
		if override != nil {
			return side(*override), KeyInvestmentFees, nil
		}
		return side(To), KeyInvestmentFees, nil
	default:
		inv := To
		if from == Investment {
			inv = From
		}
		if override != nil && *override != inv {
			return nil, "", ErrFeeCostNotChangable
		}
		return side(inv), KeyInvestmentFees, nil
	}
}

// Leg is one transaction a transfer is stored as.
type Leg struct {
	Side   Side
	Amount int64
	Kind   string // out, in or fee
}

// Legs of a transfer: money leaves the from account and enters the to
// account; a fee leaves the account that pays it.
func Legs(amount, fee int64, payer Side) []Leg {
	legs := []Leg{{From, -amount, "out"}, {To, amount, "in"}}
	if fee > 0 {
		legs = append(legs, Leg{payer, -fee, "fee"})
	}
	return legs
}
