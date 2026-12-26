package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/testpg"
)

func initNodeSnapshotDB(t testing.TB, path string) *gorm.DB {
	t.Helper()
	cleanup, err := testpg.IsolatePackage("node_snapshot")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	dbtest.InitDB(t, path)
	return database.GetDB()
}
