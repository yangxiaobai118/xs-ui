package service

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestRestoreListenerConflictRefusesEnabledLocalInboundOnPanelPort(t *testing.T) {
	inbound := &model.Inbound{Id: 3, Tag: "restore-in", Enable: true, Listen: "0.0.0.0", Port: 2053, Protocol: model.VLESS, StreamSettings: `{"network":"tcp"}`}
	settings := map[string]string{"webPort": "2053", "subEnable": "false", "webListen": ""}
	if err := restoreListenerConflict([]*model.Inbound{inbound}, settings, hostBoundSnapshot{}); err == nil || !strings.Contains(err.Error(), "already used by this panel's own web listener") {
		t.Fatalf("restore listener error = %v", err)
	}
	inbound.Enable = false
	if err := restoreListenerConflict([]*model.Inbound{inbound}, settings, hostBoundSnapshot{}); err != nil {
		t.Fatalf("disabled inbound must pass: %v", err)
	}
}
