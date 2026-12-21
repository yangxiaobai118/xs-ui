package entity

import (
	"strings"
	"testing"
)

func TestCheckSubscriptionPathsRoutable(t *testing.T) {
	base := func() *AllSetting {
		return &AllSetting{WebPort: 2053, SubPort: 2096, SubEnable: true}
	}
	same := base()
	same.SubPath = "/same/"
	same.SubJsonPath = "/same/"
	same.SubJsonEnable = true
	if err := same.CheckValid(); err == nil || !strings.Contains(err.Error(), "each subscription format needs its own path") {
		t.Fatalf("duplicate subscription paths error = %v", err)
	}
	disabled := base()
	disabled.SubPath = "/same/"
	disabled.SubJsonPath = "/same/"
	if err := disabled.CheckValid(); err != nil {
		t.Fatalf("disabled JSON path should not conflict: %v", err)
	}
	distinct := base()
	distinct.SubPath = "/raw/"
	distinct.SubJsonPath = "/json/"
	distinct.SubJsonEnable = true
	if err := distinct.CheckValid(); err != nil {
		t.Fatalf("distinct subscription paths rejected: %v", err)
	}
}
