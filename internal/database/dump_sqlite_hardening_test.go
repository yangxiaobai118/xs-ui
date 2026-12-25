package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreSQLiteRejectsNUL(t *testing.T) {
	dir := t.TempDir()
	dump := filepath.Join(dir, "nul.dump")
	if err := os.WriteFile(dump, []byte("CREATE TABLE x(a);\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := RestoreSQLite(dump, filepath.Join(dir, "out.db"))
	if err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Fatalf("RestoreSQLite with NUL = %v, want NUL error", err)
	}
}

func TestQuoteSQLiteTextEscapesNUL(t *testing.T) {
	got := quoteSQLiteText("a\x00b'")
	want := "CAST(X'61006227' AS TEXT)"
	if got != want {
		t.Fatalf("quoteSQLiteText = %q, want %q", got, want)
	}
}
