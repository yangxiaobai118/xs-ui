package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestDropDepletedSessionsWaitsForDesiredState(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	inbound := &model.Inbound{UserId: 1, Tag: "depletion-inbound", Protocol: model.VLESS, Port: 443, Enable: true, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "depleted@example.com", Enable: true}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	svc := &XrayService{}
	if err := svc.DropDepletedSessionsContext(context.Background(), []string{client.Email}); !errors.Is(err, ErrDepletionDesiredStatePending) {
		t.Fatalf("active client cutoff error = %v", err)
	}
	if err := db.Model(client).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.DropDepletedSessionsContext(context.Background(), []string{client.Email}); err != nil {
		t.Fatalf("inactive client cutoff error = %v", err)
	}
}
