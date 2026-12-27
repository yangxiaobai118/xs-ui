package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// initRoutingDB opens a throwaway database without the routing state an earlier
// test left and without the cached default config template.
func initRoutingDB(t *testing.T) {
	t.Helper()
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "x-ui.db"))
	db := database.GetDB()
	for _, rows := range []any{&model.MasterRouting{}, &model.Node{}} {
		if err := db.Where("1 = 1").Delete(rows).Error; err != nil {
			t.Fatalf("clear %T: %v", rows, err)
		}
	}
	if err := db.Where("key IN ?", []string{"xrayTemplateConfig", sharedRoutingSettingKey}).Delete(&model.Setting{}).Error; err != nil {
		t.Fatalf("reset routing settings: %v", err)
	}
}
