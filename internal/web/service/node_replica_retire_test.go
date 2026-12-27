package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

func TestRetireManagedReplicaRequiresOwnershipIdentityAndNoMembership(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	record := &model.ClientRecord{Email: "retire-replica@example.com", SubID: "sub-retire", ReplicaOwnerGuid: "master-guid", ReplicaProvenance: model.ClientReplicaProvenanceMaster}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	identity := record.ClientDeleteIdentity()
	if identity == "" {
		t.Fatal("client identity unavailable")
	}
	svc := &ClientService{}

	if _, err := svc.RetireManagedReplica(context.Background(), runtime.RetireReplicaRequest{Email: record.Email, Identity: identity, MasterGuid: "wrong-master"}); !errors.As(err, new(runtime.ReplicaRetireConflict)) {
		t.Fatalf("owner mismatch error = %v", err)
	}
	if _, err := svc.RetireManagedReplica(context.Background(), runtime.RetireReplicaRequest{Email: record.Email, Identity: "wrong-identity", MasterGuid: "master-guid"}); !errors.As(err, new(runtime.ReplicaRetireConflict)) {
		t.Fatalf("identity mismatch error = %v", err)
	}
	inbound := &model.Inbound{UserId: 1, Tag: "retire-replica-inbound", Protocol: "vless", Port: 443, Settings: "{}"}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: record.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RetireManagedReplica(context.Background(), runtime.RetireReplicaRequest{Email: record.Email, Identity: identity, MasterGuid: "master-guid"}); !errors.Is(err, runtime.ReplicaConflictHasMemberships) {
		t.Fatalf("membership error = %v", err)
	}
	if err := db.Where("client_id = ? AND inbound_id = ?", record.Id, inbound.Id).Delete(&model.ClientInbound{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RetireManagedReplica(context.Background(), runtime.RetireReplicaRequest{Email: record.Email, Identity: identity, MasterGuid: "master-guid"}); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.ClientRecord{}).Where("id = ?", record.Id).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("retired client rows = %d, want 0", count)
	}
	verified, err := (&XrayService{}).VerifyNodeReplicaRetirement(context.Background(), record.Email)
	if err != nil || !verified {
		t.Fatalf("retirement verification = (%v, %v), want (true, nil)", verified, err)
	}
}

func TestPromoteReplicaRetirementQueuesFrozenReplica(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	if err := db.Create(&model.Setting{Key: "panelGuid", Value: "master-guid"}).Error; err != nil {
		t.Fatal(err)
	}
	record := &model.ClientRecord{Email: "promote-replica@example.com", SubID: "sub-promote"}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.NodeClientReplica{NodeId: 7, ClientId: record.Id, Email: record.Email, Identity: "frozen-identity", NodeGuid: "node-guid", NodeCreatedAt: 123}).Error; err != nil {
		t.Fatal(err)
	}
	promoted, err := promoteClientReplicaRetirementsTx(db, []int{record.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(promoted) != 1 || promoted[0] != 7 {
		t.Fatalf("promoted nodes = %v, want [7]", promoted)
	}
	var pending model.NodePendingReplicaRetirement
	if err := db.Where("node_id = ? AND email = ?", 7, record.Email).Take(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if pending.Identity != "frozen-identity" || pending.MasterGuid != "master-guid" {
		t.Fatalf("pending retirement = %+v", pending)
	}
	var replicas int64
	if err := db.Model(&model.NodeClientReplica{}).Where("client_id = ?", record.Id).Count(&replicas).Error; err != nil {
		t.Fatal(err)
	}
	if replicas != 0 {
		t.Fatalf("replicas after promotion = %d, want 0", replicas)
	}
}
