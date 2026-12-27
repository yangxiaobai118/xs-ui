package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestQueueRemoteDepletionQueuesDisabledNodeClients(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	node := &model.Node{Name: "depletion-node", Guid: "receiver-guid", Enable: true}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	nodeID := node.Id
	inbound := &model.Inbound{UserId: 1, Tag: "depletion-node-in", Protocol: "vless", Port: 443, Settings: "{}", NodeID: &nodeID}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "node-disabled@example.com", Enable: true}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(client).Update("enable", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if err := queueRemoteDepletion(db, map[int][]string{node.Id: {client.Email}}); err != nil {
		t.Fatal(err)
	}
	var row model.NodePendingDepletion
	if err := db.Where("node_id = ? AND email = ?", node.Id, client.Email).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ReceiverGUID != "receiver-guid" || row.ClientID != client.Id || row.Generation == "" {
		t.Fatalf("pending depletion = %+v", row)
	}
}
