package service

import "testing"

func TestNeedsLECAFallback(t *testing.T) {
	cases := []struct {
		output string
		want   bool
	}{
		{"No EAB credentials found for ZeroSSL", true},
		{"Cannot resolve _eab_kid", true},
		{"Using CA: https://acme-v02.api.letsencrypt.org/directory", false},
		{"DNS challenge failed", false},
	}
	for _, tc := range cases {
		if got := needsLECAFallback(tc.output); got != tc.want {
			t.Errorf("needsLECAFallback(%q) = %v, want %v", tc.output, got, tc.want)
		}
	}
}
