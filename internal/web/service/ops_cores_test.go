package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManagedBinaryDetailUsesBinaryPath(t *testing.T) {
	path := filepath.Join(testTempDir(t), "xray-linux-amd64")
	if got := managedBinaryDetail(path, false); got != "not installed" {
		t.Fatalf("missing binary detail = %q, want not installed", got)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := managedBinaryDetail(path, false); got != "installed, stopped" {
		t.Fatalf("stopped binary detail = %q, want installed, stopped", got)
	}
	if got := managedBinaryDetail(path, true); got != "running" {
		t.Fatalf("running binary detail = %q, want running", got)
	}
}
