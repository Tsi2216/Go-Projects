package order

import "testing"

func TestTransitionRules(t *testing.T) {
	cases := []struct {
		from, to Status
		role     string
		want     bool
	}{
		{Pending, Accepted, "restaurant", true}, {Pending, Cancelled, "customer", true},
		{Pending, Cancelled, "restaurant", true}, {Accepted, Preparing, "restaurant", true},
		{Preparing, OnTheWay, "courier", true}, {OnTheWay, Delivered, "courier", true},
		{Delivered, Cancelled, "customer", false}, {Pending, Delivered, "courier", false},
		{Accepted, Preparing, "customer", false},
	}
	for _, tc := range cases {
		if got := CanTransition(tc.from, tc.to, tc.role); got != tc.want {
			t.Errorf("CanTransition(%s,%s,%s)=%v want %v", tc.from, tc.to, tc.role, got, tc.want)
		}
	}
}
