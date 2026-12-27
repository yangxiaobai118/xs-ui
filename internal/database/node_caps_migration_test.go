package database

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestNodeCapsColumnMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XSUI_DB_TYPE", "")
	t.Setenv("XSUI_DB_FOLDER", dir)
	t.Cleanup(func() { _ = CloseDB() })
	if err := InitDB(filepath.Join(dir, "xs-ui.db")); err != nil {
		t.Fatal(err)
	}
	db := GetDB()
	if err := db.Migrator().DropColumn(&model.Node{}, "node_caps"); err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasColumn(&model.Node{}, "node_caps") {
		t.Fatal("node_caps still present after drop")
	}
	if err := migrateNodeCapsColumn(); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasColumn(&model.Node{}, "node_caps") {
		t.Fatal("node_caps missing after migration")
	}
}
