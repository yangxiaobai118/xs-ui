package service

import (
	"strings"
	"testing"
)

func TestCheckListenAddressBindable(t *testing.T) {
	if err := checkListenAddressBindable("web listen", ""); err != nil {
		t.Fatalf("empty listen rejected: %v", err)
	}
	if err := checkListenAddressBindable("web listen", "0.0.0.0"); err != nil {
		t.Fatalf("wildcard listen rejected: %v", err)
	}
	if err := checkListenAddressBindable("web listen", "127.0.0.1"); err != nil {
		t.Fatalf("loopback listen rejected: %v", err)
	}
	err := checkListenAddressBindable("web listen", "203.0.113.1")
	if err == nil {
		t.Fatal("non-local listen address accepted")
	}
	if !strings.Contains(err.Error(), "not assigned to this server") {
		t.Fatalf("error = %q", err)
	}
}
