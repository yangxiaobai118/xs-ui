package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestCheckSQLiteIntegrity(t *testing.T) {
	okPath := filepath.Join(t.TempDir(), "ok.db")
	okDB, err := sql.Open("sqlite3", okPath)
	if err != nil {
		t.Fatalf("open ok db: %v", err)
	}
	if _, err := okDB.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := checkSQLiteIntegrity(okDB); err != nil {
		t.Fatalf("valid database rejected: %v", err)
	}
	okDB.Close()

	badPath := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(badPath, []byte("this is not a sqlite database"), 0o600); err != nil {
		t.Fatalf("write bad db: %v", err)
	}
	badDB, err := sql.Open("sqlite3", badPath)
	if err != nil {
		t.Fatalf("open bad db: %v", err)
	}
	defer badDB.Close()
	if err := checkSQLiteIntegrity(badDB); err == nil {
		t.Fatal("corrupt database passed integrity check")
	}
}
