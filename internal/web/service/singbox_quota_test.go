package service

import (
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestSingboxTrafficAggregatesAndDisablesAtQuota(t *testing.T) {
	initSingboxServiceTest(t)
	db := database.GetDB()
	rec := model.ClientRecord{Email: "quota@example.com", TotalGB: 100, Enable: true}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	inbound := model.SingboxInbound{Tag: "quota-sb", Protocol: "socks", Port: 21001, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed singbox inbound: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: rec.Email, Enable: true}).Error; err != nil {
			t.Fatalf("seed singbox client: %v", err)
		}
	}
	ct := xray.ClientTraffic{Email: rec.Email, Total: rec.TotalGB, Enable: true, Up: 30, Down: 20}
	if err := db.Create(&ct).Error; err != nil {
		t.Fatalf("seed client traffic: %v", err)
	}

	svc := &SingboxService{}
	if err := svc.addTrafficToSharedClient(rec.Email, 25, 25); err != nil {
		t.Fatalf("aggregate singbox traffic: %v", err)
	}
	var shared xray.ClientTraffic
	if err := db.Where("email = ?", rec.Email).First(&shared).Error; err != nil {
		t.Fatalf("read shared traffic: %v", err)
	}
	if shared.Up != 55 || shared.Down != 45 {
		t.Fatalf("shared traffic = %d/%d, want 55/45", shared.Up, shared.Down)
	}

	svc.reconcileClientQuotas()
	var gotRec model.ClientRecord
	if err := db.Where("email = ?", rec.Email).First(&gotRec).Error; err != nil {
		t.Fatalf("read client record: %v", err)
	}
	if gotRec.Enable {
		t.Fatal("client record stayed enabled after combined usage reached quota")
	}
	var clients []model.SingboxClient
	if err := db.Where("name = ?", rec.Email).Find(&clients).Error; err != nil {
		t.Fatalf("read singbox clients: %v", err)
	}
	for _, client := range clients {
		if client.Enable {
			t.Fatalf("singbox client %d stayed enabled after quota depletion", client.Id)
		}
	}
}

func TestSingboxQuotaReenablesAfterQuotaReset(t *testing.T) {
	initSingboxServiceTest(t)
	db := database.GetDB()
	rec := model.ClientRecord{Email: "reset@example.com", TotalGB: 100, Enable: false}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	inbound := model.SingboxInbound{Tag: "reset-sb", Protocol: "socks", Port: 21002, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed singbox inbound: %v", err)
	}
	client := model.SingboxClient{InboundId: inbound.Id, Name: rec.Email, Enable: false}
	if err := db.Create(&client).Error; err != nil {
		t.Fatalf("seed singbox client: %v", err)
	}
	ct := xray.ClientTraffic{Email: rec.Email, Total: 100, Enable: true, Up: 100, Down: 0}
	if err := db.Create(&ct).Error; err != nil {
		t.Fatalf("seed client traffic: %v", err)
	}

	if err := db.Model(&model.ClientRecord{}).Where("id = ?", rec.Id).Update("enable", true).Error; err != nil {
		t.Fatalf("re-enable record: %v", err)
	}
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", rec.Email).
		Updates(map[string]any{"up": 0, "down": 0, "enable": true}).Error; err != nil {
		t.Fatalf("reset shared traffic: %v", err)
	}
	(&SingboxService{}).reconcileClientQuotas()
	var got model.SingboxClient
	if err := db.First(&got, client.Id).Error; err != nil {
		t.Fatalf("read singbox client: %v", err)
	}
	if !got.Enable {
		t.Fatal("singbox client stayed disabled after quota reset")
	}
}
