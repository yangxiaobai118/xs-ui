package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestGetNodeTrafficSnapshotBuildsStructureAndCounters(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	inbound := &model.Inbound{UserId: 3, Tag: "snapshot-inbound", Protocol: model.VLESS, Port: 443, Up: 11, Down: 22, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "snapshot-user@example.com", Enable: true}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&xray.ClientTraffic{InboundId: inbound.Id, Email: client.Email, Enable: true, Up: 5, Down: 7, LastOnline: 12345}).Error; err != nil {
		t.Fatal(err)
	}
	snapshot, err := (&InboundService{}).GetNodeTrafficSnapshot(context.Background(), 3, "", "", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Version != 1 || snapshot.Revision == "" || snapshot.Structure == nil {
		t.Fatalf("snapshot header = %+v", snapshot)
	}
	if len(snapshot.InboundTraffic) != 1 || snapshot.InboundTraffic[0].Up != 11 || snapshot.InboundTraffic[0].Down != 22 {
		t.Fatalf("inbound traffic = %+v", snapshot.InboundTraffic)
	}
	if len(snapshot.Clients) != 1 || snapshot.Clients[0].Email != client.Email || snapshot.Clients[0].Up != 5 {
		t.Fatalf("clients = %+v", snapshot.Clients)
	}
	if len(snapshot.Structure.Attachments) != 1 || snapshot.Structure.Attachments[0].Email != client.Email {
		t.Fatalf("attachments = %+v", snapshot.Structure.Attachments)
	}
	if snapshot.LastOnlineMap[client.Email] != 12345 {
		t.Fatalf("last online = %+v", snapshot.LastOnlineMap)
	}
}

func TestGetNodeTrafficSnapshotPartsAndStaleDetection(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	inbound := &model.Inbound{UserId: 4, Tag: "part-inbound", Protocol: model.VLESS, Port: 443, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	svc := &InboundService{}
	snapshot, err := svc.GetNodeTrafficSnapshot(context.Background(), 4, "", "", true, "parts-v1")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Structure == nil || snapshot.Structure.Inbounds != nil || len(snapshot.Structure.InboundRefs) != 1 {
		t.Fatalf("parts manifest = %+v", snapshot.Structure)
	}
	ref := snapshot.Structure.InboundRefs[0]
	part, err := svc.GetNodeTrafficSnapshotPart(context.Background(), 4, ref.ID, ref.Token)
	if err != nil || part.Id != inbound.Id {
		t.Fatalf("part = %+v, err = %v", part, err)
	}
	if err := db.Model(inbound).Update("tag", "changed-tag").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetNodeTrafficSnapshotPart(context.Background(), 4, ref.ID, ref.Token); !errors.Is(err, ErrSnapshotPartStale) {
		t.Fatalf("stale part error = %v", err)
	}
}
