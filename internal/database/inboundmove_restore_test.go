package database

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestInboundMoveRestoreRequiresCompletedHistory(t *testing.T) {
	open := func(name string) (*gorm.DB, string) {
		path := filepath.Join(t.TempDir(), name)
		db, err := gorm.Open(sqlite.Open(path))
		if err != nil {
			t.Fatal(err)
		}
		pool, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pool.Close() })
		if err := db.AutoMigrate(&model.InboundMoveJob{}, &model.InboundMoveParticipant{}); err != nil {
			t.Fatal(err)
		}
		return db, path
	}
	current, _ := open("current.db")
	backup, path := open("backup.db")
	operation := uuid.NewString()
	row := model.InboundMoveParticipant{
		OperationID: operation, Role: "source", CoordinatorGUID: uuid.NewString(), InboundID: 14, LocalInboundID: 8,
		Resource: "tag:source", KeepDisabled: true, Epoch: 42,
	}
	if err := current.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	job := model.InboundMoveJob{Epoch: 51, OperationID: uuid.NewString(), InboundID: 24, KeepDisabled: true, Phase: "completed"}
	if err := current.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	history, err := ReadInboundMoveRestoreHistory(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); !errors.Is(err, ErrInboundMoveRestoreHistory) {
		t.Fatalf("backup before the move was accepted: %v", err)
	}
	if err := backup.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); !errors.Is(err, ErrInboundMoveRestoreHistory) {
		t.Fatalf("missing source release was accepted: %v", err)
	}
	if err := backup.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); err != nil {
		t.Fatalf("backup with completed history rejected: %v", err)
	}
	cancelled := model.InboundMoveJob{Epoch: 52, OperationID: uuid.NewString(), InboundID: 25, KeepDisabled: true, Phase: "cancelled"}
	unstaged := model.InboundMoveParticipant{OperationID: uuid.NewString(), Role: "destination", CoordinatorGUID: uuid.NewString(), InboundID: 26, Epoch: 53, Resource: "tag:unstaged", KeepDisabled: true}
	for _, record := range []any{&cancelled, &unstaged} {
		if err := current.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	history, err = ReadInboundMoveRestoreHistory(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); !errors.Is(err, ErrInboundMoveRestoreHistory) {
		t.Fatalf("missing cancelled history accepted: %v", err)
	}
	if err := backup.Create(&cancelled).Error; err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); !errors.Is(err, ErrInboundMoveRestoreHistory) {
		t.Fatalf("missing unstaged abort receipt accepted: %v", err)
	}
	if err := backup.Create(&unstaged).Error; err != nil {
		t.Fatal(err)
	}
	if err := history.CheckSQLite(path); err != nil {
		t.Fatalf("backup with cancelled history rejected: %v", err)
	}
	if err := current.Model(&row).Update("active_resource", row.Resource).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := ReadInboundMoveRestoreHistory(current); !errors.Is(err, ErrInboundMoveRestoreHistory) {
		t.Fatalf("restore authorized during active participant reservation: %v", err)
	}
}
