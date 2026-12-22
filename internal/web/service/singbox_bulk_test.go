package service

import "testing"

func TestNormalizeSingboxBulkIDs(t *testing.T) {
	got, err := normalizeSingboxBulkIDs([]int{3, 1, 3, 2})
	if err != nil {
		t.Fatalf("normalizeSingboxBulkIDs: %v", err)
	}
	if len(got) != 3 || got[0] != 3 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("normalized ids = %v", got)
	}
	if _, err := normalizeSingboxBulkIDs(nil); err == nil {
		t.Fatal("empty ids accepted")
	}
	if _, err := normalizeSingboxBulkIDs([]int{1, 0}); err == nil {
		t.Fatal("zero id accepted")
	}
}
