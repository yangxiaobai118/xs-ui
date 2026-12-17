package sub

import "testing"

func TestDaysLeftLabelRoundsUp(t *testing.T) {
	now := int64(1_800_000_000)
	expiryMs := (now + 30*86400 - 1) * 1000
	if got := daysLeftLabelAt(expiryMs, now); got != "30" {
		t.Fatalf("days left = %q, want 30", got)
	}
	if got := daysLeftLabelAt((now-1)*1000, now); got != "0" {
		t.Fatalf("expired days left = %q, want 0", got)
	}
	if got := daysLeftLabelAt(0, now); got != unlimitedMark {
		t.Fatalf("unlimited days left = %q", got)
	}
}

func TestTCPHeaderAcceptsRootPathForms(t *testing.T) {
	cases := []struct {
		header map[string]any
		want   bool
	}{
		{map[string]any{"request": map[string]any{}}, true},
		{map[string]any{"request": map[string]any{"path": []any{"/"}}}, true},
		{map[string]any{"request": map[string]any{"path": []string{"/x"}}}, false},
		{map[string]any{"request": map[string]any{"path": "/,/x"}}, true},
		{map[string]any{"request": map[string]any{"path": ""}}, false},
		{map[string]any{"request": map[string]any{"path": []any{"/x", 1}}}, false},
	}
	for i, tc := range cases {
		if got := tcpHeaderAcceptsRootPath(tc.header); got != tc.want {
			t.Errorf("case %d: got %v, want %v", i, got, tc.want)
		}
	}
}
