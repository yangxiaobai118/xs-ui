package controller

import "testing"

func TestCheckXrayConfigStamp(t *testing.T) {
	current := `{"outbounds":[]}`
	stamp := xrayConfigStamp(current)
	if err := checkXrayConfigStamp(stamp, current); err != nil {
		t.Fatalf("matching stamp rejected: %v", err)
	}
	if err := checkXrayConfigStamp(stamp, `{"outbounds":[{"tag":"x"}]}`); err == nil {
		t.Fatal("stale stamp accepted")
	}
	if err := checkXrayConfigStamp("", current); err != nil {
		t.Fatalf("unstamped legacy save rejected: %v", err)
	}
}
