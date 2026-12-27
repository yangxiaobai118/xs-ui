package service

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSyncClientInboundsMirrorsThePanelClient(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))
	db := database.GetDB()

	record := model.ClientRecord{Email: "alice@example.com", UUID: "uuid-1", Password: "pw-1", SubID: "sub-1", Flow: "xtls-rprx-vision", Enable: true}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create client record: %v", err)
	}
	plain := model.SingboxInbound{Tag: "sb-plain", Protocol: "vless", Listen: "127.0.0.1", Port: 20443, Enable: true, Security: "none"}
	reality := model.SingboxInbound{Tag: "sb-reality", Protocol: "vless", Listen: "127.0.0.1", Port: 20444, Enable: true, Security: "reality"}
	for _, inbound := range []*model.SingboxInbound{&plain, &reality} {
		if err := db.Create(inbound).Error; err != nil {
			t.Fatalf("create inbound: %v", err)
		}
	}

	svc := &SingboxService{}
	changed, err := svc.SyncClientInbounds("alice@example.com", []int{plain.Id, reality.Id}, "")
	if err != nil || !changed {
		t.Fatalf("SyncClientInbounds() = %v, %v; want changed", changed, err)
	}
	var plainRow, realityRow model.SingboxClient
	if err := db.Where("inbound_id = ?", plain.Id).First(&plainRow).Error; err != nil {
		t.Fatalf("plain row: %v", err)
	}
	if plainRow.Name != "alice@example.com" || plainRow.UUID != "uuid-1" || plainRow.Password != "pw-1" || plainRow.SubId != "sub-1" || !plainRow.Enable {
		t.Fatalf("plain row = %+v, want the panel client's identity", plainRow)
	}
	if plainRow.Flow != "" {
		t.Fatalf("plain vless inbound kept flow %q, want it trimmed", plainRow.Flow)
	}
	if err := db.Where("inbound_id = ?", reality.Id).First(&realityRow).Error; err != nil {
		t.Fatalf("reality row: %v", err)
	}
	if realityRow.Flow != "xtls-rprx-vision" {
		t.Fatalf("reality row flow = %q, want the panel flow", realityRow.Flow)
	}

	// A credential edit on the panel client flows into every synced row.
	if err := db.Model(&model.ClientRecord{}).Where("id = ?", record.Id).Updates(map[string]any{"uuid": "uuid-2", "enable": false}).Error; err != nil {
		t.Fatalf("update client record: %v", err)
	}
	if changed, err := svc.SyncClientInbounds("alice@example.com", []int{plain.Id, reality.Id}, ""); err != nil || !changed {
		t.Fatalf("re-sync = %v, %v; want changed", changed, err)
	}
	if err := db.Where("inbound_id = ?", plain.Id).First(&plainRow).Error; err != nil {
		t.Fatalf("reload row: %v", err)
	}
	if plainRow.UUID != "uuid-2" || plainRow.Enable {
		t.Fatalf("re-synced row = %+v, want uuid-2 and disabled", plainRow)
	}

	// Removing the inbounds from the client detaches every credential.
	if changed, err := svc.SyncClientInbounds("alice@example.com", nil, ""); err != nil || !changed {
		t.Fatalf("detach sync = %v, %v; want changed", changed, err)
	}
	var count int64
	if err := db.Model(&model.SingboxClient{}).Count(&count).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("%d synced rows left after detach, want 0", count)
	}
}

func TestSyncClientInboundsRejectsUnknownClient(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))

	_, err := (&SingboxService{}).SyncClientInbounds("missing@example.com", []int{1}, "")
	if err == nil || !strings.Contains(err.Error(), `client "missing@example.com" not found`) {
		t.Fatalf("SyncClientInbounds(unknown) = %v, want a not-found error", err)
	}
}
