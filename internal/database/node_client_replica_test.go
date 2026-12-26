package database_test

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestReplicaCaptureAndClearRoundTrip(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	node := &model.Node{Name: "replica-node", Address: "127.0.0.1", Port: 2053, ApiToken: "fixture"}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	record := &model.ClientRecord{Email: "replica-client@example.com", SubID: "sub-replica"}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	if record.CreatedAt <= 0 || record.ClientDeleteIdentity() == "" {
		t.Fatalf("client identity not initialized: %+v", record)
	}
	if err := database.CaptureFormerPeerReplicasTx(db, node.Id, []int{record.Id}); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.NodeClientReplica{}).Where("node_id = ? AND client_id = ?", node.Id, record.Id).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("captured replicas = %d, want 1", count)
	}

	inbound := &model.Inbound{UserId: 1, NodeID: &node.Id, Tag: "replica-node-inbound", Protocol: "vless", Port: 443, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: record.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.CaptureFormerPeerReplicasTx(db, node.Id, []int{record.Id}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.NodeClientReplica{}).Where("node_id = ? AND client_id = ?", node.Id, record.Id).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("still-linked capture changed replicas to %d, want 1", count)
	}
	if err := database.ClearFormerPeerReplicasTx(db, node.Id, []int{record.Id}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.NodeClientReplica{}).Where("node_id = ? AND client_id = ?", node.Id, record.Id).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("replicas after clear = %d, want 0", count)
	}
}
