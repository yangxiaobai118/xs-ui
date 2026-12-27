package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/inbounddetails"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestInboundBadgeClientsPageFiltersAndRejectsStaleRevision(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "badge.db"))
	inbound := model.Inbound{
		UserId: 1, Tag: "badge-inbound", Port: 24443, Protocol: model.VLESS, Enable: true,
		Settings: `{"clients":[{"email":"a@example.test","enable":true,"comment":"A"},{"email":"b@example.test","enable":false,"comment":"B"},{"email":"c@example.test","enable":true}]}`,
	}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []xray.ClientTraffic{
		{InboundId: inbound.Id, Email: "a@example.test", Enable: true, Up: 1, Down: 2, Total: 100},
		{InboundId: inbound.Id, Email: "b@example.test", Enable: false},
		{InboundId: inbound.Id, Email: "c@example.test", Enable: true, Up: 10, Down: 20, Total: 10},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := new(InboundService)
	ctx := context.Background()
	firstQuery, err := inbounddetails.Parse("all", "1", "1", "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.GetInboundBadgeClients(ctx, 1, inbound.Id, firstQuery)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Available || first.Total != 3 || len(first.Items) != 1 || first.Items[0].Email != "a@example.test" ||
		first.Items[0].Comment != "A" || !first.HasMore || first.Revision == "" {
		t.Fatalf("first page = %+v", first)
	}
	secondQuery, err := inbounddetails.Parse("all", "2", "1", first.Revision)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.GetInboundBadgeClients(ctx, 1, inbound.Id, secondQuery)
	if err != nil {
		t.Fatal(err)
	}
	if second.Stale || len(second.Items) != 1 || second.Items[0].Email != "b@example.test" {
		t.Fatalf("second page = %+v", second)
	}
	activeQuery, err := inbounddetails.Parse("active", "1", "50", "")
	if err != nil {
		t.Fatal(err)
	}
	active, err := svc.GetInboundBadgeClients(ctx, 1, inbound.Id, activeQuery)
	if err != nil {
		t.Fatal(err)
	}
	if active.Total != 1 || active.Items[0].Email != "a@example.test" {
		t.Fatalf("active page = %+v", active)
	}
	if err := db.Model(&model.Inbound{}).Where("id = ?", inbound.Id).
		Update("settings", `{"clients":[{"email":"a@example.test","enable":true,"comment":"A"},{"email":"c@example.test","enable":true}]}`).Error; err != nil {
		t.Fatal(err)
	}
	stale, err := svc.GetInboundBadgeClients(ctx, 1, inbound.Id, secondQuery)
	if err != nil {
		t.Fatal(err)
	}
	if !stale.Stale || len(stale.Items) != 0 || stale.HasMore {
		t.Fatalf("stale page = %+v", stale)
	}
}

func TestInboundBadgeClientsUnavailableForMixed(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "badge-mixed.db"))
	inbound := model.Inbound{UserId: 1, Tag: "badge-mixed", Port: 24444, Protocol: model.Mixed, Enable: true, Settings: `{"clients":[]}`}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	query, err := inbounddetails.Parse("all", "1", "50", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := (&InboundService{}).GetInboundBadgeClients(context.Background(), 1, inbound.Id, query)
	if err != nil {
		t.Fatal(err)
	}
	if page.Available || page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("mixed badge page = %+v", page)
	}
}
