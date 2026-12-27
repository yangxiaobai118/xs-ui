package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestOpsPortsFlagConflictingListener(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))
	db := database.GetDB()
	for _, inbound := range []model.Inbound{
		{Tag: "any", Remark: "any", Port: 24443, Listen: "0.0.0.0", Enable: true},
		{Tag: "loopback", Remark: "loopback", Port: 24443, Listen: "127.0.0.1", Enable: true},
	} {
		if err := db.Create(&inbound).Error; err != nil {
			t.Fatalf("seed inbound: %v", err)
		}
	}

	conflicts := 0
	for _, port := range (&OpsService{}).Ports() {
		if port.Port == 24443 && port.Conflict {
			conflicts++
		}
	}
	if conflicts != 2 {
		t.Fatalf("conflicting 24443 listeners flagged = %d, want 2", conflicts)
	}
}
