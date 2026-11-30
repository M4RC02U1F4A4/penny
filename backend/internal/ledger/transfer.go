package ledger

// Side of a transfer.
type Side int

const (
	From Side = iota
	To
)

// System category keys: Investimenti and its subcategory Spese di gestione,
// and Cashback (issue #110). The store creates the categories and finds
// them by these keys, never by name.
const (
	KeyInvestments    = "investments"
	KeyInvestmentFees = "investment_fees"
	KeyCashback       = "cashback"
)

// Assignable says whether a system category can also be picked by hand:
// Cashback can (a lump-sum cashback not tied to an expense), the others are
// assigned by the server only.
func Assignable(key string) bool { return key == KeyCashback }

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
// cost. ok is false when override names a side the accounts do not allow
// (the API's fee_cost_not_changeable).
func FeeCost(from, to Kind, override *Side) (cost *Side, systemKey string, ok bool) {
	side := func(s Side) *Side { return &s }
	switch {
	case from == Cash && to == Cash:
		if override != nil {
			return nil, "", false
		}
		return nil, "", true
	case from == Investment && to == Investment:
		if override != nil {
			return side(*override), KeyInvestmentFees, true
		}
		return side(To), KeyInvestmentFees, true
	default:
		inv := To
		if from == Investment {
			inv = From
		}
		if override != nil && *override != inv {
			return nil, "", false
		}
		return side(inv), KeyInvestmentFees, true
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
