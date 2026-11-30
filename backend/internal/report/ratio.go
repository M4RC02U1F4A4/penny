package report

import "math/big"

// ratioBP is num/den in basis points, rounded half away from zero; nil when
// den ≤ 0.
func ratioBP(num, den int64) *int {
	return ratioBPBig(big.NewInt(num), big.NewInt(den))
}

func ratioBPBig(num, den *big.Int) *int {
	if den.Sign() <= 0 {
		return nil
	}
	r := new(big.Rat).SetFrac(new(big.Int).Mul(num, big.NewInt(10000)), den)
	// round half away from zero
	f, _ := r.Float64()
	var v int
	if f >= 0 {
		v = int(f + 0.5)
	} else {
		v = -int(-f + 0.5)
	}
	return &v
}
