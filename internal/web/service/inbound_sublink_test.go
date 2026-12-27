package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

type fakeInboundLinkProvider struct{}

func (fakeInboundLinkProvider) SubLinksForSubId(string, string) ([]string, error) {
	return nil, nil
}

func (fakeInboundLinkProvider) HandImportSubLinksForSubId(string, string) ([]string, error) {
	return nil, nil
}

func (fakeInboundLinkProvider) LinksForClient(string, *model.Inbound, string) []string {
	return nil
}

func (fakeInboundLinkProvider) LinksForInbounds(_ string, inbounds []*model.Inbound) []string {
	out := make([]string, 0, len(inbounds))
	for _, inbound := range inbounds {
		out = append(out, inbound.Tag)
	}
	return out
}

func TestGetInboundLinksFiltersByOwner(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	inbound := &model.Inbound{UserId: 7, Tag: "link-filter", Protocol: model.VLESS, Port: 443, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	RegisterSubLinkProvider(fakeInboundLinkProvider{})
	t.Cleanup(func() { RegisterSubLinkProvider(nil) })
	links, err := (&InboundService{}).GetInboundLinks("panel.example", 7, inbound.Id)
	if err != nil || len(links) != 1 || links[0] != inbound.Tag {
		t.Fatalf("links = %v, err = %v", links, err)
	}
	if _, err := (&InboundService{}).GetInboundLinks("panel.example", 8, inbound.Id); err == nil {
		t.Fatal("cross-user inbound link export must fail")
	}
}
