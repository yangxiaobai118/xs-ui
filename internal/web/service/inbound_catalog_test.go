package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestGetInboundCatalogReturnsMetadata(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	inbound := &model.Inbound{UserId: 5, Tag: "catalog-tag", Remark: "catalog", Listen: "0.0.0.0", Protocol: "vless", Port: 443, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := (&InboundService{}).GetInboundCatalog(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Id != inbound.Id || rows[0].Tag != "catalog-tag" || rows[0].Protocol != model.VLESS || rows[0].Port != 443 {
		t.Fatalf("catalog = %+v", rows)
	}
}
