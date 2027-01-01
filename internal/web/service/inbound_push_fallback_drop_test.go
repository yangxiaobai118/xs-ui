package service

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func TestPushedFallbacksNameOnlyTheRulesTheNodeDoesNotTake(t *testing.T) {
	setupConflictDB(t)
	node := &model.Node{Name: "edge", Address: "203.0.113.10", Port: 2053, Scheme: "https", ApiToken: "fixture", Enable: true}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatalf("seed node: %v", err)
	}
	live := seedLocalInbound(t, "local-live", 10001, true)
	if err := database.GetDB().Model(live).Update("node_id", node.Id).Error; err != nil {
		t.Fatalf("bind inbound to node: %v", err)
	}
	pushed := &model.Inbound{
		Tag: "master-edge", Enable: true, Port: 10443, Protocol: model.VLESS,
		Settings: `{"fallbacks":[{"dest":"127.0.0.1:10001","xver":0},{"dest":"127.0.0.1:10009","xver":0}]}`,
		NodeID:   &node.Id,
	}
	err := validatePushedInbound(pushed, nil)
	if !errors.Is(err, wirecodec.InboundFallbackInvalid) {
		t.Fatalf("err = %v, want InboundFallbackInvalid", err)
	}
	var refused wirecodec.RefusedFallbacks
	if !errors.As(err, &refused) {
		t.Fatalf("err = %v, want it to name the refused dests", err)
	}
	if !reflect.DeepEqual([]string(refused), []string{"127.0.0.1:10009"}) {
		t.Fatalf("refused = %v, want only the unserved dest", refused)
	}
}

func TestNodePushDropsOnlyTheRefusedFallbacks(t *testing.T) {
	setupConflictDB(t)
	master := &model.Inbound{
		Tag: "master", Enable: true, Listen: "0.0.0.0", Port: 443, Protocol: model.VLESS,
		Settings:       `{"clients":[{"id":"11111111-1111-4111-8111-111111111111","email":"master@example.test","enable":true}]}`,
		StreamSettings: `{"network":"tcp","security":"tls"}`,
	}
	if err := database.GetDB().Create(master).Error; err != nil {
		t.Fatal(err)
	}
	rows := []model.InboundFallback{
		{MasterId: master.Id, ChildId: 0, Dest: "127.0.0.1:9001"},
		{MasterId: master.Id, ChildId: 0, Dest: "127.0.0.1:9002"},
	}
	if err := database.GetDB().Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	svc := &InboundService{}
	db := database.GetDB()
	all, err := svc.buildInboundForNodePush(db, master)
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsFallbackDests(t, all.Settings); !reflect.DeepEqual(got, []string{"127.0.0.1:9001", "127.0.0.1:9002"}) {
		t.Fatalf("full push dests = %v", got)
	}
	reduced, err := svc.buildInboundForNodePushDropping(db, master, map[string]struct{}{"127.0.0.1:9002": {}})
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsFallbackDests(t, reduced.Settings); !reflect.DeepEqual(got, []string{"127.0.0.1:9001"}) {
		t.Fatalf("reduced push dests = %v, want the other rule kept", got)
	}
}

func settingsFallbackDests(t *testing.T, settings string) []string {
	t.Helper()
	var parsed struct {
		Fallbacks []struct {
			Dest string `json:"dest"`
		} `json:"fallbacks"`
	}
	if err := json.Unmarshal([]byte(settings), &parsed); err != nil {
		t.Fatalf("parse settings: %v", err)
	}
	out := make([]string, 0, len(parsed.Fallbacks))
	for _, f := range parsed.Fallbacks {
		out = append(out, f.Dest)
	}
	return out
}
