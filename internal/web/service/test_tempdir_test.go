package service

import (
	"os"
	"testing"
	"time"
)

// t.TempDir has no retry for delete-pending files on Windows; service tests need one.
func testTempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "xsui-service-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(5 * time.Second)
		for {
			err := os.RemoveAll(dir)
			if err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Errorf("remove test temp dir: %v", err)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return dir
}
