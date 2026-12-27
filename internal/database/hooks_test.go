package database

import (
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/gorm"
)

func TestInitHooksRunOnInitAndPropagateErrors(t *testing.T) {
	initHooksMu.Lock()
	saved := append([]func(*gorm.DB) error(nil), initHooks...)
	initHooksMu.Unlock()
	t.Cleanup(func() {
		initHooksMu.Lock()
		initHooks = saved
		initHooksMu.Unlock()
		_ = CloseDB()
	})

	dir := t.TempDir()
	t.Cleanup(func() { _ = CloseDB() })
	tmp := t.TempDir()

	var hookDB *gorm.DB
	RegisterInitHook(func(d *gorm.DB) error {
		hookDB = d
		return nil
	})
	if err := InitDB(filepath.Join(dir, "hooks.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	if hookDB == nil {
		t.Fatal("init hook was not invoked during InitDB")
	}
	if GetDB() != hookDB {
		t.Fatal("published DB after InitDB does not match hook DB")
	}

	wantErr := errors.New("hook install failed")
	RegisterInitHook(func(*gorm.DB) error { return wantErr })
	if err := InitDB(filepath.Join(tmp, "hooks-fail.db")); !errors.Is(err, wantErr) {
		t.Fatalf("InitDB err = %v, want %v", err, wantErr)
	}
}
