// AC#11: exit 1 when the exact (unrounded) 5xx percentage is greater than P.
// Summary.ExceedsErrorRate must use strict greater-than on the exact
// percentage and return false when there are zero requests.
package report

import (
	"math/big"
	"testing"
)

func TestTFGenExceedsErrorRate(t *testing.T) {
	cases := []struct {
		name   string
		total  uint64
		errors uint64
		p      string
		want   bool
	}{
		{"exactly equal is not exceeding", 100, 5, "5", false},
		{"just above threshold", 100, 6, "5", true},
		{"just below threshold", 100, 4, "5", false},
		{"unrounded 1/3 above 33.33", 3, 1, "33.33", true},
		{"unrounded 1/3 not above 33.34", 3, 1, "33.34", false},
		{"unrounded 1/3 rounds to 33.3 but exceeds 33.3", 3, 1, "33.3", true},
		{"11.76 style: 2 of 17 exceeds 11.76", 17, 2, "11.76", true},
		{"2 of 17 not above 11.77", 17, 2, "11.77", false},
		{"zero requests is false for P=0", 0, 0, "0", false},
		{"zero requests is false for P=5", 0, 0, "5", false},
		{"no errors with P=0 is false", 10, 0, "0", false},
		{"one error with P=0 is true", 10, 1, "0", true},
		{"all errors exceed 99.99", 4, 4, "99.99", true},
		{"all errors not above 100", 4, 4, "100", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := new(big.Rat).SetString(tc.p)
			if !ok {
				t.Fatalf("bad P %q", tc.p)
			}
			s := &Summary{Requests: tc.total}
			s.Status[4] = tc.errors
			if got := s.ExceedsErrorRate(p); got != tc.want {
				t.Errorf("total=%d 5xx=%d P=%s: got %v, want %v",
					tc.total, tc.errors, tc.p, got, tc.want)
			}
		})
	}
}
