package service

import (
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSyncInboundStampsAndClearsReplicaProvenance(t *testing.T) {
	setupBulkDB(t)
	source := []model.Client{{Email: "provenance@x", ID: "44444444-4444-4444-8444-444444444444", SubID: "sp", Enable: true, LimitIP: 1}}
	inbound := mkInbound(t, 21099, model.VLESS, clientsSettings(t, source))
	master := &ClientService{FromNodeSync: true, MasterGuid: "master-guid"}
	if err := master.SyncInbound(nil, inbound.Id, source); err != nil {
		t.Fatal(err)
	}
	var record model.ClientRecord
	if err := database.GetDB().Where("email = ?", "provenance@x").First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.ReplicaOwnerGuid != "master-guid" || record.ReplicaProvenance != model.ClientReplicaProvenanceMaster {
		t.Fatalf("master provenance = %q/%q", record.ReplicaOwnerGuid, record.ReplicaProvenance)
	}
	source[0].LimitIP = 2
	local := &ClientService{WriteOrigin: ClientWriteOriginLocalOperator}
	if err := local.SyncInbound(nil, inbound.Id, source); err != nil {
		t.Fatal(err)
	}
	if err := database.GetDB().Where("email = ?", "provenance@x").First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.ReplicaOwnerGuid != "" || record.ReplicaProvenance != model.ClientReplicaProvenanceLocalClaimed {
		t.Fatalf("local provenance = %q/%q", record.ReplicaOwnerGuid, record.ReplicaProvenance)
	}
}
