package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestClientAttachBindingsRejectChangedRecord(t *testing.T) {
	setupBulkDB(t)
	db := database.GetDB()
	createdAt := time.Now().UnixMilli()
	record := &model.ClientRecord{Email: "attach-bind@test", CreatedAt: createdAt, SubID: ""}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	loaded, err := (&ClientService{}).GetRecordByEmail(nil, record.Email)
	if err != nil {
		t.Fatal(err)
	}
	bindings := newClientAttachBindings(database.ConnectionGeneration(), []*model.ClientRecord{loaded})
	client := loaded.ToClient()
	bindings.prepare(client)
	if client.SubID == "" || client.CreatedAt != createdAt {
		t.Fatalf("legacy identity not prepared once: subId=%q createdAt=%d", client.SubID, client.CreatedAt)
	}
	if err := runSerializedTx(func(tx *gorm.DB) error {
		return bindings.check(tx, []string{loaded.Email})
	}); err != nil {
		t.Fatalf("unchanged binding rejected: %v", err)
	}
	if err := db.Model(&model.ClientRecord{}).Where("id = ?", loaded.Id).Update("comment", "changed").Error; err != nil {
		t.Fatal(err)
	}
	err = runSerializedTx(func(tx *gorm.DB) error {
		return bindings.check(tx, []string{loaded.Email})
	})
	if !errors.Is(err, errClientAttachChanged) {
		t.Fatalf("changed binding error = %v, want %v", err, errClientAttachChanged)
	}
}
