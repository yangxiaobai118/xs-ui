package service

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestDeletingOneClientKeepsSharedSubIDDevices(t *testing.T) {
	initClientHwidTestDB(t)
	db := database.GetDB()
	first := &model.ClientRecord{Email: "first@example.com", SubID: "shared-sub", UUID: "11111111-1111-4111-8111-111111111111", Enable: true}
	second := &model.ClientRecord{Email: "second@example.com", SubID: "shared-sub", UUID: "22222222-2222-4222-8222-222222222222", Enable: true}
	if err := db.Create(first).Error; err != nil {
		t.Fatalf("seed first client: %v", err)
	}
	if err := db.Create(second).Error; err != nil {
		t.Fatalf("seed second client: %v", err)
	}
	for _, device := range []string{"device-one", "device-two"} {
		if err := db.Create(&model.ClientHwid{SubID: "shared-sub", HwidHash: hashHwid(device)}).Error; err != nil {
			t.Fatalf("seed device %s: %v", device, err)
		}
	}

	svc := &ClientService{}
	if _, err := svc.Delete(&InboundService{}, first.Id, false); err != nil {
		t.Fatalf("delete first client: %v", err)
	}
	var devices int64
	if err := db.Model(&model.ClientHwid{}).Where("sub_id = ?", "shared-sub").Count(&devices).Error; err != nil {
		t.Fatalf("count shared devices: %v", err)
	}
	if devices != 2 {
		t.Fatalf("deleting one owner removed shared devices: got %d, want 2", devices)
	}

	if _, err := svc.Delete(&InboundService{}, second.Id, false); err != nil {
		t.Fatalf("delete last client: %v", err)
	}
	if err := db.Model(&model.ClientHwid{}).Where("sub_id = ?", "shared-sub").Count(&devices).Error; err != nil {
		t.Fatalf("count final devices: %v", err)
	}
	if devices != 0 {
		t.Fatalf("last owner deletion left %d devices", devices)
	}
}

func TestAllocateBulkSubIDsGivesEveryClientItsOwnSubscription(t *testing.T) {
	payloads := []ClientCreatePayload{
		{SubIDPrefix: "team", Client: model.Client{Email: "a@example.com"}},
		{SubIDPrefix: "team", Client: model.Client{Email: "b@example.com"}},
	}
	got, err := allocateBulkSubIDs(payloads)
	if err != nil {
		t.Fatalf("allocateBulkSubIDs: %v", err)
	}
	if len(got) != 2 || got[0].Client.SubID == got[1].Client.SubID {
		t.Fatalf("bulk subIds = %q, %q; want distinct values", got[0].Client.SubID, got[1].Client.SubID)
	}
	for _, payload := range got {
		if !strings.HasPrefix(payload.Client.SubID, "team-") {
			t.Fatalf("bulk subId %q lost its prefix", payload.Client.SubID)
		}
	}
	if _, err := allocateBulkSubIDs([]ClientCreatePayload{{
		SubIDPrefix: "team", Client: model.Client{SubID: "explicit"},
	}}); err == nil {
		t.Fatal("subId plus subIdPrefix must be refused")
	}
}
