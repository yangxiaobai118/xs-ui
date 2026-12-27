package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestLocalNodeFleetCountsClassifiesOnlyLocalMemberships(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	localInbound := &model.Inbound{UserId: 1, Tag: "local-fleet", Protocol: "vless", Port: 443, Settings: "{}"}
	remoteNodeID := 9
	remoteInbound := &model.Inbound{UserId: 1, Tag: "remote-fleet", Protocol: "vless", Port: 8443, Settings: "{}", NodeID: &remoteNodeID}
	if err := db.Create(localInbound).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(remoteInbound).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	clients := []*model.ClientRecord{
		{Email: "local-active@example.com", Enable: true},
		{Email: "local-disabled@example.com", Enable: false},
		{Email: "local-depleted@example.com", Enable: true},
		{Email: "remote-only@example.com", Enable: true},
	}
	for _, client := range clients {
		if err := db.Create(client).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(clients[1]).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := db.Create(&model.ClientInbound{ClientId: clients[i].Id, InboundId: localInbound.Id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.ClientInbound{ClientId: clients[3].Id, InboundId: remoteInbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&xray.ClientTraffic{Email: clients[2].Email, ExpiryTime: now - 1000}).Error; err != nil {
		t.Fatal(err)
	}
	counts, err := (&NodeService{}).localNodeFleetCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.InboundCount != 1 || counts.ClientCount != 3 || counts.ActiveCount != 1 || counts.DisabledCount != 1 || counts.DepletedCount != 1 {
		t.Fatalf("local fleet counts = %+v", counts)
	}
}
