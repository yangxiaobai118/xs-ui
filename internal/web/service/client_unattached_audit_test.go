package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestAuditUnattachedClientsClassifiesProvenance(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	db := database.GetDB()
	seed := []model.ClientRecord{
		{Email: "managed@example.com", ReplicaOwnerGuid: "master-guid"},
		{Email: "orphan@example.com", SyncOrphanedAt: 123},
		{Email: "local@example.com", ReplicaProvenance: model.ClientReplicaProvenanceLocal},
		{Email: "historical@example.com"},
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	report, err := (&ClientService{}).AuditUnattachedClients(context.Background(), UnattachedClientAuditParams{IncludeSummary: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Items) != 4 || report.Summary == nil || report.Summary.TotalUnattached != 4 {
		t.Fatalf("report = %+v", report)
	}
	counts := report.Summary.CountsByClass
	if counts[UnattachedClassManagedReplica] != 1 || counts[UnattachedClassSyncOrphanMarked] != 1 || counts[UnattachedClassExplicitLocal] != 1 || counts[UnattachedClassUnknownHistorical] != 1 {
		t.Fatalf("class counts = %+v", counts)
	}
}
