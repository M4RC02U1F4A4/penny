package report

import (
	"math"
	"math/big"
)

// ratioBP is num/den in basis points, rounded half away from zero; nil when
// den ≤ 0.
func ratioBP(num, den int64) *int {
	return ratioBPBig(big.NewInt(num), big.NewInt(den))
}

var (
	tenThousand = big.NewInt(10000)
	maxInt      = big.NewInt(math.MaxInt)
	minInt      = big.NewInt(math.MinInt)
)

// ratioBPBig is ratioBP on big integers, exact, and clamped to the int
// range.
func ratioBPBig(num, den *big.Int) *int {
	if den.Sign() <= 0 {
		return nil
	}
	scaled := new(big.Int).Mul(num, tenThousand)
	q, r := new(big.Int).QuoRem(scaled, den, new(big.Int)) // q truncated toward zero
	// Half away from zero: |r| ≥ den/2, that is 2|r| ≥ den.
	if new(big.Int).Lsh(new(big.Int).Abs(r), 1).Cmp(den) >= 0 {
		if scaled.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	var v int
	switch {
	case q.Cmp(maxInt) > 0:
		v = math.MaxInt
	case q.Cmp(minInt) < 0:
		v = math.MinInt
	default:
		v = int(q.Int64())
	}
	return &v
}

// mul is a × b without int64 overflow.
func mul(a, b int64) *big.Int { return new(big.Int).Mul(big.NewInt(a), big.NewInt(b)) }
