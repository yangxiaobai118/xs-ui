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

type scriptedDeleteRuntime struct {
	fakeNodeRuntime
	failures map[string]error
}

func (f *scriptedDeleteRuntime) DeleteClient(_ context.Context, email string) error {
	if err := f.failures[email]; err != nil {
		return err
	}
	f.deleteClient.Add(1)
	return nil
}

func seedPendingClientDeletes(t *testing.T, nodeID int, emails ...string) {
	t.Helper()
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	if _, err := queueNodeClientDeletes(database.GetDB(), &nodeID, emails); err != nil {
		t.Fatalf("queue node client deletes: %v", err)
	}
}

func TestNodeClientDeleteIsQuarantinedWithoutHoldingTheRest(t *testing.T) {
	const nodeID = 7
	seedPendingClientDeletes(t, nodeID, "blocked@example.test", "ok@example.test")
	rt := &scriptedDeleteRuntime{failures: map[string]error{
		"blocked@example.test": runtime.ErrNodeDeleteBindingMismatch,
	}}

	if err := deliverNodeClientDeletes(context.Background(), nodeID, rt, nodeMoveFences{}); err != nil {
		t.Fatalf("a quarantined deletion must not leave the queue blocking: %v", err)
	}
	if rt.deleteClient.Load() != 1 {
		t.Fatalf("DeleteClient calls = %d, want the deliverable row processed", rt.deleteClient.Load())
	}
	db := database.GetDB()
	var blocked model.NodePendingClientDelete
	if err := db.Where("node_id = ? AND email = ?", nodeID, "blocked@example.test").First(&blocked).Error; err != nil {
		t.Fatalf("quarantined row is gone: %v", err)
	}
	if blocked.RecoveryState != "identity_mismatch" {
		t.Fatalf("recovery_state = %q, want identity_mismatch", blocked.RecoveryState)
	}
	var visible int64
	if err := db.Model(&model.NodePendingClientDelete{}).
		Where("node_id = ? AND recovery_state = ?", nodeID, "").Count(&visible).Error; err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("deliverable backlog = %d, want 0", visible)
	}
}

func TestNodeClientDeleteTransientFailureDoesNotStopLaterRows(t *testing.T) {
	const nodeID = 8
	seedPendingClientDeletes(t, nodeID, "a-failing@example.test", "b-ok@example.test")
	rt := &scriptedDeleteRuntime{failures: map[string]error{
		"a-failing@example.test": errors.New("node offline"),
	}}

	err := deliverNodeClientDeletes(context.Background(), nodeID, rt, nodeMoveFences{})
	if !errors.Is(err, ErrNodeClientDeletePending) {
		t.Fatalf("err = %v, want ErrNodeClientDeletePending for the remaining row", err)
	}
	if rt.deleteClient.Load() != 1 {
		t.Fatalf("DeleteClient calls = %d, want the later row still attempted", rt.deleteClient.Load())
	}
	var remaining []model.NodePendingClientDelete
	if err := database.GetDB().Where("node_id = ?", nodeID).Find(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].Email != "a-failing@example.test" {
		t.Fatalf("remaining rows = %+v, want only the failing one", remaining)
	}
	if remaining[0].RecoveryState != "" {
		t.Fatalf("transient failure was quarantined: %q", remaining[0].RecoveryState)
	}
}

func TestQuarantinedNodeClientDeleteIsClearedWhenClientReturns(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()
	node := &model.Node{Name: "q-node", Address: "127.0.0.1", Port: 2053, Scheme: "https", ApiToken: "fixture", Enable: true}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	nodeID := node.Id
	inbound := &model.Inbound{UserId: 1, NodeID: &nodeID, Tag: "q-in", Enable: true, Protocol: model.VLESS, Port: 10005, Settings: `{"clients":[]}`}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := &model.ClientRecord{Email: "returned@example.test"}
	if err := db.Create(client).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: inbound.Id}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := queueNodeClientDeletes(db, &nodeID, []string{client.Email}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.NodePendingClientDelete{}).
		Where("node_id = ? AND email = ?", nodeID, client.Email).
		Update("recovery_state", "identity_mismatch").Error; err != nil {
		t.Fatal(err)
	}

	rt := &fakeNodeRuntime{}
	if err := deliverNodeClientDeletes(context.Background(), nodeID, rt, nodeMoveFences{}); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if rt.deleteClient.Load() != 0 {
		t.Fatalf("DeleteClient calls = %d, want 0 for a client that is present again", rt.deleteClient.Load())
	}
	var left int64
	if err := db.Model(&model.NodePendingClientDelete{}).Where("node_id = ?", nodeID).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("quarantined row count = %d, want 0 after the client returned", left)
	}
}
