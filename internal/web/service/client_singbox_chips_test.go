package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestAttachSingboxInboundsFillsPage(t *testing.T) {
	dir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dir)
	dbtest.InitDB(t, filepath.Join(dir, "xs-ui.db"))
	db := database.GetDB()

	inbound := &model.SingboxInbound{Tag: "us-anytls", Protocol: "anytls", Port: 50001, Enable: true}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: "chips@example.com", Enable: true}).Error; err != nil {
		t.Fatalf("seed client: %v", err)
	}

	items := []ClientSlim{{Email: "chips@example.com"}}
	attachSingboxInbounds(items)
	if len(items[0].SingboxInbounds) != 1 {
		t.Fatalf("attachments = %#v", items[0].SingboxInbounds)
	}
	got := items[0].SingboxInbounds[0]
	if got.Tag != "us-anytls" || got.Protocol != "anytls" {
		t.Fatalf("attachment = %#v", got)
	}
}
