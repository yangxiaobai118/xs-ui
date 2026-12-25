package service

import (
	"context"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSingboxInboundViewUsesRecordedClientTraffic(t *testing.T) {
	initSingboxServiceTest(t)
	db := database.GetDB()
	inbound := model.SingboxInbound{Tag: "recorded-sb", Protocol: "socks", Port: 21111, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: "a@example.com", Up: 10, Down: 20, Enable: true}).Error; err != nil {
		t.Fatalf("seed enabled client: %v", err)
	}
	if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: "b@example.com", Up: 5, Down: 7, Enable: false}).Error; err != nil {
		t.Fatalf("seed disabled client: %v", err)
	}

	views, err := (&SingboxService{}).InboundsWithTraffic(context.Background())
	if err != nil {
		t.Fatalf("InboundsWithTraffic: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("views = %+v, want one inbound", views)
	}
	if views[0].Up != 15 || views[0].Down != 27 || views[0].ClientCount != 2 {
		t.Fatalf("view = %+v, want recorded 15/27 and client count 2", views[0])
	}
}
