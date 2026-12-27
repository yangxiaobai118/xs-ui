// Package dbtest opens throwaway panel databases for tests. Migrating a new
// SQLite file costs ~850ms under -race; copying a migrated template ~130ms.
package dbtest

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
)

var migrated struct {
	once sync.Once
	data []byte
	err  error
}

// InitDB opens a new, fully migrated panel database at path and closes it when
// t ends. Reopen an existing file with database.InitDB instead.
func InitDB(t testing.TB, path string) {
	t.Helper()
	if config.GetDBKind() != "postgres" {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("dbtest.InitDB would overwrite existing %s; reopen it with database.InitDB", path)
		}
		data, err := migratedTemplate()
		if err != nil {
			t.Fatalf("build template database: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("create database dir: %v", err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("copy template database: %v", err)
		}
	}
	if err := database.InitDB(path); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { removeTestDBFiles(t, path) })
	t.Cleanup(func() { _ = database.CloseDB() })
	// A serving panel always has its first user; a copied template already does.
	if _, _, err := database.EnsureFirstUser(); err != nil {
		t.Fatalf("EnsureFirstUser: %v", err)
	}
}

// Windows can keep delete-pending SQLite files in a temp directory after CloseDB.
func removeTestDBFiles(t testing.TB, path string) {
	t.Helper()
	if config.GetDBKind() == "postgres" {
		return
	}
	files := []string{path, path + "-wal", path + "-shm"}
	deadline := time.Now().Add(2 * time.Second)
	for {
		var firstErr error
		for _, file := range files {
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
		if firstErr == nil {
			if err := removeEmptyTestDBDir(filepath.Dir(path)); err == nil {
				return
			} else {
				firstErr = err
			}
		}
		if time.Now().After(deadline) {
			t.Errorf("remove test database files: %v", firstErr)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func removeEmptyTestDBDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cwdInfo, cwdErr := os.Stat(cwd)
	dirInfo, dirErr := os.Stat(dir)
	if cwdErr == nil && dirErr == nil && os.SameFile(cwdInfo, dirInfo) {
		return nil
	}
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func migratedTemplate() ([]byte, error) {
	migrated.once.Do(func() {
		dir, err := os.MkdirTemp("", "xsui-dbtest-")
		if err != nil {
			migrated.err = err
			return
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "template.db")
		if err := database.InitDB(path); err != nil {
			migrated.err = err
			return
		}
		if _, _, err := database.EnsureFirstUser(); err != nil {
			migrated.err = err
			return
		}
		// Closing the last connection checkpoints the WAL into the main file.
		if err := database.CloseDB(); err != nil {
			migrated.err = err
			return
		}
		migrated.data, migrated.err = os.ReadFile(path)
	})
	return migrated.data, migrated.err
}
