package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestInboundSummaryCountsClientsAndDepletion(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))
	db := database.GetDB()
	inbound := model.Inbound{
		UserId: 1, Enable: true, Tag: "summary", Protocol: model.VLESS, Port: 443,
		Settings: `{"clients":[{"email":"alice","enable":true},{"email":"bob","enable":true}]}`,
	}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("create inbound: %v", err)
	}
	if err := db.Create(&xray.ClientTraffic{InboundId: inbound.Id, Email: "alice", Up: 10, Down: 0, Total: 10}).Error; err != nil {
		t.Fatalf("create traffic: %v", err)
	}

	rows, err := (&InboundService{}).GetInboundSummaries(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetInboundSummaries: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("summary rows = %d, want 1", len(rows))
	}
	if rows[0].Counts.Total != 2 || rows[0].Counts.Active != 1 || rows[0].Counts.Depleted != 1 {
		t.Fatalf("summary counts = %+v, want 2 total, 1 active, 1 depleted", rows[0].Counts)
	}

	rows, err = (&InboundService{}).GetInboundSummaries(context.Background(), 2)
	if err != nil {
		t.Fatalf("GetInboundSummaries for another user: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("summary rows for another user = %d, want 0", len(rows))
	}
}
