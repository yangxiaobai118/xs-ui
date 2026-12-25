package service

import (
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestAddInboundPreservesExistingClientLifecycle(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()
	const email = "keep-quota@example.com"
	rec := model.ClientRecord{
		Email: email, UUID: "11111111-1111-1111-1111-111111111111",
		TotalGB: 3298534883328, ExpiryTime: 1893456000000, Enable: false,
		SubID: "keep-sub", LimitIP: 2, TgID: 42, Reset: 7,
	}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	ib := makeInboundWithSubSortIndex("quota-preserve", 7201, 0)
	ib.Settings = clientsSettings(t, []model.Client{{
		Email: email, ID: rec.UUID, SubID: rec.SubID, TotalGB: 0, ExpiryTime: 0, Enable: true,
	}})
	if _, _, err := (&InboundService{}).AddInbound(ib); err != nil {
		t.Fatalf("AddInbound: %v", err)
	}
	var got model.ClientRecord
	if err := db.Where("email = ?", email).First(&got).Error; err != nil {
		t.Fatalf("reload client record: %v", err)
	}
	if got.TotalGB != rec.TotalGB || got.ExpiryTime != rec.ExpiryTime || got.Enable != rec.Enable {
		t.Fatalf("client lifecycle changed: total=%d expiry=%d enable=%v", got.TotalGB, got.ExpiryTime, got.Enable)
	}
	if got.SubID != rec.SubID || got.LimitIP != rec.LimitIP || got.TgID != rec.TgID || got.Reset != rec.Reset {
		t.Fatalf("client settings changed: %+v", got)
	}
}
