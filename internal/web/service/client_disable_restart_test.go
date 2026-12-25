package service

import (
	"context"
	"errors"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// The manual switch applies through the runtime, and the core's API removal
// drops the credential only: whether the live session ends is what the setting
// asks for, exactly as on the auto-disable path #6533 reports from.
func TestManualClientDisableHonoursRestartSetting(t *testing.T) {
	const email = "manual-disable@example.com"

	for _, tc := range []struct {
		name    string
		setting bool
		want    bool
	}{
		{"setting on", true, true},
		{"setting off", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupConflictDB(t)
			setRestartOnClientDisable(t, tc.setting)

			mgr := runtime.NewManager(runtime.LocalDeps{APIPort: func() int { return 0 }})
			mgr.SetLocalRuntimeOverride(&fakeNodeRuntime{})
			runtime.SetManager(mgr)
			t.Cleanup(func() { runtime.SetManager(nil) })

			seedInboundConflict(t, "manual-disable", "0.0.0.0", 50055, model.VLESS, `{"network":"tcp"}`,
				`{"clients":[{"email":"`+email+`","id":"5f2eb9d6-3a2f-4a55-9812-6ea1e2f7a333","enable":true}]}`)
			inbound := loadInboundByTag(t, "manual-disable")

			inboundSvc := InboundService{}
			clientSvc := ClientService{}
			clients, err := inboundSvc.GetClients(inbound)
			if err != nil {
				t.Fatalf("GetClients: %v", err)
			}
			if err := clientSvc.SyncInbound(nil, inbound.Id, clients); err != nil {
				t.Fatalf("SyncInbound: %v", err)
			}
			if err := database.GetDB().Create(&xray.ClientTraffic{InboundId: inbound.Id, Email: email, Enable: true}).Error; err != nil {
				t.Fatalf("seed traffic: %v", err)
			}

			changed, needRestart, err := clientSvc.SetClientEnableByEmail(&inboundSvc, email, false)
			if err != nil {
				t.Fatalf("SetClientEnableByEmail: %v", err)
			}
			if !changed {
				t.Fatal("the disable must be recorded")
			}
			if needRestart != tc.want {
				t.Fatalf("needRestart = %v, want %v", needRestart, tc.want)
			}
		})
	}
}

func TestNoteLocalXrayRevocationQueuesRestart(t *testing.T) {
	previous := isNeedXrayRestart.Swap(false)
	t.Cleanup(func() { isNeedXrayRestart.Store(previous) })
	noteLocalXrayRevocation(&model.Inbound{Protocol: model.VLESS})
	if !isNeedXrayRestart.Load() {
		t.Fatal("local client revocation must queue a restart")
	}
}

type revocationRefusingRuntime struct{ fakeNodeRuntime }

func (*revocationRefusingRuntime) RemoveUser(context.Context, *model.Inbound, string) error {
	return errors.New("remove refused")
}

func (*revocationRefusingRuntime) DelInbound(context.Context, *model.Inbound) error {
	return errors.New("delete refused")
}

func resetRestartFlag(t *testing.T) {
	t.Helper()
	previous := isNeedXrayRestart.Swap(false)
	t.Cleanup(func() { isNeedXrayRestart.Store(previous) })
}

func TestBulkDisableQueuesRestartWhenRemoveUserFails(t *testing.T) {
	resetRestartFlag(t)
	setupBulkDB(t)
	useTestRuntimeManager(t).SetLocalRuntimeOverride(&revocationRefusingRuntime{})

	client := model.Client{Email: "bulk-disable-fail@example.test", ID: "11111111-1111-4111-8111-111111111111", SubID: "bulk-disable-fail", Enable: true}
	ib := mkInbound(t, 52101, model.VLESS, clientsSettings(t, []model.Client{client}))
	svc := &ClientService{}
	if err := svc.SyncInbound(nil, ib.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}
	_, needRestart, err := svc.BulkSetEnable(&InboundService{}, []string{client.Email}, false)
	if err != nil {
		t.Fatalf("BulkSetEnable: %v", err)
	}
	if !needRestart {
		t.Fatal("failed bulk disable must report the restart it needs")
	}
	if !isNeedXrayRestart.Load() {
		t.Fatal("failed bulk disable must queue an Xray restart even if the caller ignores needRestart")
	}
}

func TestBulkDeleteQueuesRestartWhenRemoveUserFails(t *testing.T) {
	resetRestartFlag(t)
	setupBulkDB(t)
	useTestRuntimeManager(t).SetLocalRuntimeOverride(&revocationRefusingRuntime{})

	client := model.Client{Email: "bulk-delete-fail@example.test", ID: "22222222-2222-4222-8222-222222222222", SubID: "bulk-delete-fail", Enable: true}
	ib := mkInbound(t, 52102, model.VLESS, clientsSettings(t, []model.Client{client}))
	svc := &ClientService{}
	if err := svc.SyncInbound(nil, ib.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}
	mkTraffic(t, ib.Id, client.Email, 0, 0, 0, 0, true)
	_, needRestart, err := svc.BulkDelete(&InboundService{}, []string{client.Email}, false)
	if err != nil {
		t.Fatalf("BulkDelete: %v", err)
	}
	if !needRestart {
		t.Fatal("failed bulk delete must report the restart it needs")
	}
	if !isNeedXrayRestart.Load() {
		t.Fatal("failed bulk delete must queue an Xray restart even if the caller ignores needRestart")
	}
}

func TestInboundDisableQueuesRestartWhenDelInboundFails(t *testing.T) {
	resetRestartFlag(t)
	setupBulkDB(t)
	useTestRuntimeManager(t).SetLocalRuntimeOverride(&revocationRefusingRuntime{})

	ib := mkInbound(t, 52103, model.VLESS, `{"clients":[]}`)
	needRestart, err := (&InboundService{}).SetInboundEnable(ib.Id, false)
	if err != nil {
		t.Fatalf("SetInboundEnable: %v", err)
	}
	if !needRestart {
		t.Fatal("failed inbound disable must report the restart it needs")
	}
	if !isNeedXrayRestart.Load() {
		t.Fatal("failed inbound disable must queue an Xray restart even if the caller ignores needRestart")
	}
}

func TestDelInboundQueuesRestartWhenRuntimeDeleteFails(t *testing.T) {
	resetRestartFlag(t)
	setupBulkDB(t)
	useTestRuntimeManager(t).SetLocalRuntimeOverride(&revocationRefusingRuntime{})

	ib := mkInbound(t, 52104, model.VLESS, `{"clients":[]}`)
	needRestart, err := (&InboundService{}).DelInbound(ib.Id)
	if err != nil {
		t.Fatalf("DelInbound: %v", err)
	}
	if !needRestart {
		t.Fatal("failed inbound delete must report the restart it needs")
	}
	if !isNeedXrayRestart.Load() {
		t.Fatal("failed inbound delete must queue an Xray restart even if the caller ignores needRestart")
	}
}

func TestTrafficRevocationQueuesRestartWhenRuntimeApplyFails(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action trafficLocalApplyAction
	}{
		{"remove user", trafficRemoveUser},
		{"disable inbound", trafficDisableInbound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetRestartFlag(t)
			useTestRuntimeManager(t).SetLocalRuntimeOverride(&revocationRefusingRuntime{})
			plan := trafficLocalApplyPlan{
				action:  tc.action,
				inbound: model.Inbound{Tag: "traffic-revoke", Protocol: model.VLESS, Enable: true},
				email:   "traffic-revoke@example.test",
			}
			if !(&InboundService{}).applyTrafficMutationBatch(&trafficMutationBatch{localPlans: []trafficLocalApplyPlan{plan}}) {
				t.Fatal("failed traffic revocation must report the restart it needs")
			}
			if !isNeedXrayRestart.Load() {
				t.Fatal("failed traffic revocation must queue an Xray restart even if the caller ignores needRestart")
			}
		})
	}
}
