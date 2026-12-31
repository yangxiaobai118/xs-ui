package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/inboundmove"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func seedLocalInbound(t *testing.T, tag string, port int, enable bool) *model.Inbound {
	t.Helper()
	in := &model.Inbound{
		Tag: tag, Enable: enable, Listen: "127.0.0.1", Port: port, Protocol: model.VLESS,
		Settings:       `{"clients":[{"id":"11111111-1111-4111-8111-111111111111","email":"local@example.test","enable":true}]}`,
		StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	if err := database.GetDB().Create(in).Error; err != nil {
		t.Fatalf("seed local inbound %s: %v", tag, err)
	}
	return in
}

func pushedFallbackInbound(dest string) *model.Inbound {
	return &model.Inbound{
		Tag: "master-edge", Enable: true, Port: 10443, Protocol: model.VLESS,
		Settings: `{"fallbacks":[{"dest":"` + dest + `","xver":0}]}`,
	}
}

func TestNodeBoundFallbackMustReachAListenerOnThatNode(t *testing.T) {
	setupConflictDB(t)
	node := &model.Node{Name: "edge", Address: "203.0.113.10", Port: 2053, Scheme: "https", ApiToken: "fixture", Enable: true}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatalf("seed node: %v", err)
	}
	live := seedLocalInbound(t, "local-live", 10001, true)
	off := seedLocalInbound(t, "local-off", 10002, false)
	for _, ib := range []*model.Inbound{live, off} {
		if err := database.GetDB().Model(ib).Update("node_id", node.Id).Error; err != nil {
			t.Fatalf("bind inbound to node: %v", err)
		}
	}

	cases := []struct {
		name, dest string
		allowed    bool
	}{
		{"live inbound", "127.0.0.1:10001", true},
		{"no listener", "127.0.0.1:10003", false},
		{"disabled inbound", "127.0.0.1:10002", false},
		{"public target", "example.com:10003", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pushed := pushedFallbackInbound(tc.dest)
			pushed.NodeID = &node.Id
			err := validatePushedInbound(pushed, nil)
			if tc.allowed {
				if err != nil {
					t.Fatalf("allowed fallback refused: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("fallback to an unserved local port was accepted")
			}
			if !errors.Is(err, wirecodec.InboundFallbackInvalid) {
				t.Fatalf("reason = %v, want InboundFallbackInvalid", err)
			}
		})
	}
}

// On the node itself no listener is known while its core is down, so a local fallback is refused.
func TestLocalFallbackIsRefusedWhileTheCoreIsNotServingIt(t *testing.T) {
	setupConflictDB(t)
	previousProcess, previousResult := xrayState.snapshot()
	xrayState.replace(nil)
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process, xrayState.result = previousProcess, previousResult
		xrayState.mu.Unlock()
	})
	seedLocalInbound(t, "local-live", 10001, true)

	if err := validatePushedInbound(pushedFallbackInbound("127.0.0.1:10001"), nil); !errors.Is(err, wirecodec.InboundFallbackInvalid) {
		t.Fatalf("fallback to a port no running core serves: err = %v, want InboundFallbackInvalid", err)
	}
	if err := validatePushedInbound(pushedFallbackInbound("example.com:10003"), nil); err != nil {
		t.Fatalf("public fallback refused: %v", err)
	}
}

func TestMovedInboundIsCheckedLikeAPushedOne(t *testing.T) {
	setupConflictDB(t)
	seedLocalInbound(t, "local-live", 10001, true)

	row := pushedFallbackInbound("127.0.0.1:10003")
	row.Port = 10444
	if err := checkMoveStageDestination(database.GetDB(), row, nil); !errors.Is(err, wirecodec.InboundFallbackInvalid) {
		t.Fatalf("move to an unserved local fallback: err = %v, want InboundFallbackInvalid", err)
	}

	envRow := pushedFallbackInbound("127.0.0.1:10001")
	envRow.Port = 10445
	envRow.Settings = `{"fallbacks":[{"dest":"env:OUTBOUND"}]}`
	if err := checkMoveStageDestination(database.GetDB(), envRow, nil); err == nil {
		t.Fatal("moved inbound with an env reference was accepted")
	}

	unsupported := &model.Inbound{Tag: "mt", Enable: true, Port: 10446, Protocol: model.MTProto, Settings: `{}`}
	if err := checkMoveStageDestination(database.GetDB(), unsupported, nil); !errors.Is(err, inboundmove.ErrInvalidPlan) {
		t.Fatalf("unsupported protocol move: err = %v, want ErrInvalidPlan", err)
	}
}

func TestFoldKeyMatchesTheCoresCaseFolding(t *testing.T) {
	if got := foldKey("hysteriaſettings"); got != "hysteriasettings" {
		t.Fatalf("foldKey = %q, want the folded key", got)
	}
}

func TestMoveStageDestinationRefusesEnvRefsFromAnotherServer(t *testing.T) {
	dbDir := testTempDir(t)
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	row := &model.Inbound{Tag: "moved-env", Enable: false, Port: 10447, Protocol: model.VLESS, Settings: `{"fallbacks":[{"dest":"env:OUTBOUND"}]}`}
	if err := checkMoveStageDestination(database.GetDB(), row, nil); err == nil {
		t.Fatal("a moved inbound may not carry the source panel's environment reference")
	}
}
