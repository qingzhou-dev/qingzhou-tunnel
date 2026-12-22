package buildinfo

import "testing"

func TestCompareAndIsOutdated(t *testing.T) {
	cases := []struct {
		cur, latest string
		outdated    bool
	}{
		{"0.1.0", "0.1.0", false},
		{"v0.1.0", "0.1.0", false},
		{"0.1.0", "0.1.1", true},
		{"0.1.2", "0.1.10", true},
		{"0.2.0", "0.1.9", false},
		{"0.1.0", "0.2.0", true},
		{"dev", "0.1.0", true},
		{"", "0.1.0", true},
		{"0.1.0", "dev", false},
	}
	for _, tc := range cases {
		if got := IsOutdated(tc.cur, tc.latest); got != tc.outdated {
			t.Errorf("IsOutdated(%q, %q) = %v, want %v", tc.cur, tc.latest, got, tc.outdated)
		}
	}
}
