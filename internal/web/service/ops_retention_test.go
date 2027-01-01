package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/config"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSetRetentionRejectsOutOfRange(t *testing.T) {
	svc := &OpsService{}
	if err := svc.SetRetention(-1, 10); err == nil {
		t.Fatal("negative audit days accepted")
	}
	if err := svc.SetRetention(10, -1); err == nil {
		t.Fatal("negative snapshot count accepted")
	}
}

func TestCleanupRetentionPrunesAuditAndSnapshots(t *testing.T) {
	dir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dir)
	dbtest.InitDB(t, filepath.Join(dir, "xs-ui.db"))
	db := database.GetDB()

	snapDir := filepath.Join(config.GetDBFolderPath(), "snapshots")
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatalf("mkdir snapshots: %v", err)
	}
	now := time.Now()
	for i, name := range []string{"snapshot-old.json", "snapshot-mid.json", "snapshot-new.json"} {
		path := filepath.Join(snapDir, name)
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatalf("write snapshot: %v", err)
		}
		at := now.Add(time.Duration(i-2) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}

	old := now.AddDate(0, 0, -60).UnixMilli()
	fresh := now.UnixMilli()
	db.Create(&model.AuditLog{At: old, Actor: "panel", Action: "old", Detail: ""})
	db.Create(&model.AuditLog{At: fresh, Actor: "panel", Action: "fresh", Detail: ""})

	svc := &OpsService{}
	if err := svc.SetRetention(30, 2); err != nil {
		t.Fatalf("set retention: %v", err)
	}
	if err := svc.CleanupRetention(); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	var audit []model.AuditLog
	db.Find(&audit)
	if len(audit) != 1 || audit[0].Action != "fresh" {
		t.Fatalf("audit remains = %#v", audit)
	}

	snapshots, err := svc.Snapshots()
	if err != nil {
		t.Fatalf("snapshots: %v", err)
	}
	if len(snapshots) != 2 {
		t.Fatalf("snapshot count = %d, want 2", len(snapshots))
	}
	for _, snapshot := range snapshots {
		if snapshot.Name == "snapshot-old.json" {
			t.Fatal("oldest snapshot was kept")
		}
	}
}

func TestCleanupRetentionPrunesExpiredRevokedSessions(t *testing.T) {
	dir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dir)
	dbtest.InitDB(t, filepath.Join(dir, "xs-ui.db"))
	db := database.GetDB()
	now := time.Now().UnixMilli()
	for _, row := range []model.RevokedSession{
		{Id: "expired", ExpiresAt: now - 3600_000},
		{Id: "live", ExpiresAt: now + 3600_000},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := (&OpsService{}).CleanupRetention(); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	var ids []string
	if err := db.Model(&model.RevokedSession{}).Order("id").Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "live" {
		t.Fatalf("revoked sessions = %v, want only the live one", ids)
	}
}
