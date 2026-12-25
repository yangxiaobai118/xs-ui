package common

import "testing"

func TestFirstUseDays(t *testing.T) {
	cases := []struct {
		expiry int64
		want   string
	}{
		{-7 * 86400000, "7"},
		{-36 * 3600000, "1.5"},
		{-6 * 3600000, "0.25"},
		{-60000, "<0.01"},
	}
	for _, tc := range cases {
		if got := FirstUseDays(tc.expiry); got != tc.want {
			t.Errorf("FirstUseDays(%d) = %q, want %q", tc.expiry, got, tc.want)
		}
	}
}
