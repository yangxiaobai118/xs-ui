package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestNodePresencePublishesScopedIdentity(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "presence.db"))
	process := useOnlineTestProcess(t)
	svc := &InboundService{}
	node := &model.Node{Id: 1, Name: "n1", Address: "127.0.0.1", Port: 2096, ApiToken: "tok", Enable: true, Status: "online", Guid: "presence-parent"}
	seedNodeRow(t, db, node)
	createNodeInboundWithClient(t, db, node.Id, "n1-own", 42501, "shared")

	poll, err := svc.BeginNodePresencePoll(context.Background(), node.Id)
	if err != nil {
		t.Fatal(err)
	}
	report := &xray.NodeOnlineReport{Hosts: map[string]xray.NodeOnlineHost{
		node.Guid: {Emails: []string{"shared", "shared"}, Active: []string{"n1-own"}},
	}}
	attempt, err := svc.PublishNodePresence(context.Background(), node, poll, node.Guid, report, time.Now())
	if err != nil {
		t.Fatalf("PublishNodePresence: %v (%+v)", err, attempt)
	}
	if attempt.Outcome != xray.PresenceComplete || attempt.Matched != 1 {
		t.Fatalf("attempt = %+v, want complete with one matched client", attempt)
	}
	sample := process.GetNodeOnlineObservations(time.Now())[node.Id]
	if sample.Status != "fresh" || sample.Total != 1 {
		t.Fatalf("online observation = %+v, want fresh with total 1", sample)
	}

	if err := db.Model(&model.Node{}).Where("id = ?", node.Id).Update("port", 2097).Error; err != nil {
		t.Fatal(err)
	}
	poll, err = svc.BeginNodePresencePoll(context.Background(), node.Id)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err = svc.PublishNodePresence(context.Background(), node, poll, node.Guid, report, time.Now())
	if !errors.Is(err, ErrIneligibleNodeSnapshot) {
		t.Fatalf("changed node scope error = %v, attempt=%+v", err, attempt)
	}
}

func TestScheduledSnapshotAuthorityFencesAdoption(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "authority.db"))
	useOnlineTestProcess(t)
	svc := &InboundService{}
	node := &model.Node{Name: "n1", Address: "127.0.0.1", Port: 2096, ApiToken: "tok", Enable: true, Status: "online", Guid: "scheduled-authority"}
	seedNodeRow(t, db, node)
	snap := func() *runtime.TrafficSnapshot {
		return &runtime.TrafficSnapshot{Inbounds: []*model.Inbound{{
			Tag: "scheduled-new", Port: 42501, Protocol: model.VLESS, Listen: "127.0.0.1", Settings: `{"clients":[]}`,
		}}}
	}

	if err := db.Model(&model.Node{}).Where("id = ?", node.Id).Update("config_dirty", true).Error; err != nil {
		t.Fatal(err)
	}
	fence := &NodeConfigFence{}
	authority, err := fence.Capture(context.Background(), node)
	if err != nil {
		t.Fatal(err)
	}
	if authority.MayAdopt() {
		t.Fatal("dirty node authority admitted adoption")
	}
	stamp, err := ReadNodeMovePollStamp(context.Background(), node.Id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergeScheduledNodeTraffic(context.Background(), node, snap(), svc.BeginNodeOnlinePoll(node.Id), time.Now(), stamp, authority, true, nil); err != nil {
		t.Fatalf("fenced merge: %v", err)
	}
	var count int64
	if err := db.Model(&model.Inbound{}).Where("tag = ?", "scheduled-new").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("fenced merge adopted a new inbound")
	}

	if err := db.Model(&model.Node{}).Where("id = ?", node.Id).Update("config_dirty", false).Error; err != nil {
		t.Fatal(err)
	}
	fence = &NodeConfigFence{}
	authority, err = fence.Capture(context.Background(), node)
	if err != nil {
		t.Fatal(err)
	}
	if !authority.MayAdopt() {
		t.Fatal("clean node authority did not admit adoption")
	}
	stamp, err = ReadNodeMovePollStamp(context.Background(), node.Id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergeScheduledNodeTraffic(context.Background(), node, snap(), svc.BeginNodeOnlinePoll(node.Id), time.Now(), stamp, authority, true, nil); err != nil {
		t.Fatalf("clean merge: %v", err)
	}
	if err := db.Model(&model.Inbound{}).Where("tag = ?", "scheduled-new").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("clean merge adopted %d inbounds, want 1", count)
	}
}

func TestScheduledFencedUsageCreditsOnlyVerifiedClients(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "fenced.db"))
	useOnlineTestProcess(t)
	svc := &InboundService{}
	node := &model.Node{Name: "n1", Address: "127.0.0.1", Port: 2096, ApiToken: "tok", Enable: true, Status: "online", Guid: "fenced-usage"}
	seedNodeRow(t, db, node)
	createNodeInboundWithClient(t, db, node.Id, "n1-own", 42501, "shared")
	var inbound model.Inbound
	if err := db.Where("tag = ?", "n1-own").Take(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	var record model.ClientRecord
	if err := db.Where("email = ?", "shared").Take(&record).Error; err != nil {
		t.Fatal(err)
	}
	client := model.Client{
		ID: record.UUID, Email: record.Email, Enable: record.Enable, Password: record.Password,
		Auth: record.Auth, Secret: record.Secret, PublicKey: record.PublicKey, PreSharedKey: record.PreSharedKey,
		SubID: record.SubID, CreatedAt: record.CreatedAt,
	}
	inbound.Settings = string(mustJSON(t, map[string]any{"clients": []model.Client{client}}))
	if err := db.Model(&inbound).Update("settings", inbound.Settings).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&xray.ClientTraffic{InboundId: inbound.Id, Email: "shared", Enable: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Node{}).Where("id = ?", node.Id).Update("config_dirty", true).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	snap := &runtime.TrafficSnapshot{Inbounds: []*model.Inbound{{
		Id: inbound.Id, Tag: inbound.Tag, Port: inbound.Port, Protocol: inbound.Protocol, Listen: inbound.Listen,
		OriginNodeGuid: inbound.OriginNodeGuid, Settings: inbound.Settings,
		ClientStats: []xray.ClientTraffic{
			{Email: "shared", Up: 120, Down: 80, LastOnline: now},
			{Email: "intruder", Up: 999, Down: 999, LastOnline: now},
		},
	}}, OnlineEmails: []string{"intruder"}}
	authority, err := (&NodeConfigFence{}).Capture(context.Background(), node)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := ReadNodeMovePollStamp(context.Background(), node.Id)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(up, down int64) {
		t.Helper()
		snap.Inbounds[0].ClientStats[0].Up, snap.Inbounds[0].ClientStats[0].Down = up, down
		if _, err := svc.MergeScheduledNodeTraffic(context.Background(), node, snap, svc.BeginNodeOnlinePoll(node.Id), time.Now(), stamp, authority, true, nil); err != nil {
			t.Fatalf("fenced merge: %v", err)
		}
	}
	merge(120, 80)
	var baseline model.NodeClientTraffic
	if err := db.Where("node_id = ? AND email = ?", node.Id, "shared").Take(&baseline).Error; err != nil {
		t.Fatal(err)
	}
	if baseline.Up != 120 || baseline.Down != 80 {
		t.Fatalf("first observation baseline = %d/%d, want 120/80", baseline.Up, baseline.Down)
	}
	merge(160, 110)
	var shared xray.ClientTraffic
	if err := db.Where("email = ?", "shared").Take(&shared).Error; err != nil {
		t.Fatal(err)
	}
	if shared.Up != 40 || shared.Down != 30 {
		t.Fatalf("verified client delta = %d/%d, want 40/30", shared.Up, shared.Down)
	}
	var intruders int64
	if err := db.Model(&model.ClientRecord{}).Where("email = ?", "intruder").Count(&intruders).Error; err != nil {
		t.Fatal(err)
	}
	if intruders != 0 {
		t.Fatal("fenced accounting created an unverified client")
	}
}
