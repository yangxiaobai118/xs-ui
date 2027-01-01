package job

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestFlushStoppedTrafficCommitsQueuedSamples(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	db := database.GetDB()
	client := xray.ClientTraffic{Email: "settled@example.test", Enable: true, Total: 10}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	job := NewXrayTrafficJob()
	job.outgoing = []*xrayTrafficSample{{
		id:      "outgoing-1",
		clients: []*xray.ClientTraffic{{Email: client.Email, Up: 7}},
	}}

	if err := job.FlushStoppedTraffic(); err != nil {
		t.Fatalf("FlushStoppedTraffic: %v", err)
	}
	if err := db.First(&client, client.Id).Error; err != nil {
		t.Fatal(err)
	}
	if client.Up != 7 {
		t.Fatalf("client up = %d, want the queued final sample committed", client.Up)
	}
	if job.hasOutgoing() {
		t.Fatal("outgoing queue was not drained")
	}
}

func TestRunCommitsOutgoingSampleWhileCoreStopped(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	db := database.GetDB()
	client := xray.ClientTraffic{Email: "outgoing-run@example.test", Enable: true, Total: 10}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	job := NewXrayTrafficJob()
	if job.xrayService.IsXrayRunning() {
		t.Fatal("test requires a stopped Xray")
	}
	job.outgoing = []*xrayTrafficSample{{
		id:      "outgoing-run",
		clients: []*xray.ClientTraffic{{Email: client.Email, Up: 5}},
	}}

	job.Run()
	if err := db.First(&client, client.Id).Error; err != nil {
		t.Fatal(err)
	}
	if client.Up != 5 {
		t.Fatalf("client up = %d, want the queued final sample committed by Run", client.Up)
	}
	if job.hasOutgoing() {
		t.Fatal("outgoing queue was not drained by Run")
	}
}
