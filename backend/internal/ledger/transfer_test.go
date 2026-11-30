package ledger

import (
	"reflect"
	"testing"
)

func TestFeeCost(t *testing.T) {
	from, to := From, To
	cases := []struct {
		name     string
		f, t     Kind
		override *Side
		cost     *Side
		key      string
		ok       bool
	}{
		{"cash to cash", Cash, Cash, nil, nil, "", true},
		{"cash to cash with override", Cash, Cash, &from, nil, "", false},
		{"cash to investment", Cash, Investment, nil, &to, KeyInvestmentFees, true},
		{"investment to cash", Investment, Cash, nil, &from, KeyInvestmentFees, true},
		{"cash to investment, override to cash", Cash, Investment, &from, nil, "", false},
		{"cash to investment, override same", Cash, Investment, &to, &to, KeyInvestmentFees, true},
		{"investment to investment", Investment, Investment, nil, &to, KeyInvestmentFees, true},
		{"investment to investment, override", Investment, Investment, &from, &from, KeyInvestmentFees, true},
	}
	for _, c := range cases {
		cost, key, ok := FeeCost(c.f, c.t, c.override)
		if ok != c.ok || key != c.key || !reflect.DeepEqual(cost, c.cost) {
			t.Errorf("%s: %v %q %v", c.name, deref(cost), key, ok)
		}
	}
}

func deref(s *Side) any {
	if s == nil {
		return nil
	}
	return *s
}

func TestLegs(t *testing.T) {
	got := Legs(40000, 295, From)
	want := []Leg{{From, -40000, "out"}, {To, 40000, "in"}, {From, -295, "fee"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := Legs(40000, 0, From); len(got) != 2 {
		t.Fatalf("no fee: %+v", got)
	}
	if got := Legs(10000, 200, To); got[2] != (Leg{To, -200, "fee"}) {
		t.Fatalf("fee paid by the receiving account: %+v", got[2])
	}
}
