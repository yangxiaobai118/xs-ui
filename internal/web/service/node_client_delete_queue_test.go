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

type failingDeleteRuntime struct{ fakeNodeRuntime }

func (f *failingDeleteRuntime) DeleteClient(context.Context, string) error {
	return errors.New("node offline")
}

func TestQueueNodeClientDeletesIsDurableAndRetryable(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	nodeID := 7
	email := "pending-delete@example.com"
	rows, err := queueNodeClientDeletes(db, &nodeID, []string{email})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Generation == "" {
		t.Fatalf("queued rows = %+v", rows)
	}
	var count int64
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ? AND email = ?", nodeID, email).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("pending rows = %d, want 1", count)
	}

	failing := &failingDeleteRuntime{}
	if err := deliverNodeClientDeletes(context.Background(), nodeID, failing, nodeMoveFences{}); err == nil {
		t.Fatal("delivery succeeded while node was offline")
	}
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ? AND email = ?", nodeID, email).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("pending rows after failure = %d, want 1", count)
	}

	rt := &fakeNodeRuntime{}
	if err := deliverNodeClientDeletes(context.Background(), nodeID, rt, nodeMoveFences{}); err != nil {
		t.Fatal(err)
	}
	if rt.deleteClient.Load() != 1 {
		t.Fatalf("DeleteClient calls = %d, want 1", rt.deleteClient.Load())
	}
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ? AND email = ?", nodeID, email).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("pending rows after delivery = %d, want 0", count)
	}
}

func TestDelInboundClientQueuesNodeDeleteBeforePush(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	node := &model.Node{Name: "offline-delete-node", Address: "127.0.0.1", Port: 2053, ApiToken: "fixture", Status: "offline", Enable: true}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	nodeID := node.Id
	inbound := &model.Inbound{UserId: 1, NodeID: &nodeID, Tag: "queued-node-delete", Protocol: "vless", Port: 443, Settings: `{"clients":[{"email":"queued-delete@example.com","id":"11111111-1111-4111-8111-111111111111","enable":true}]}`}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "queued-delete@example.com"}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := (&ClientService{}).DelInboundClientByEmail(&InboundService{}, inbound.Id, client.Email, false, true); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ? AND email = ?", nodeID, client.Email).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("pending deletes after offline full delete = %d, want 1", count)
	}
}
