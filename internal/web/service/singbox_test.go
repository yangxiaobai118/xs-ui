package service

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func initSingboxServiceTest(t *testing.T) {
	t.Helper()
	dir := testTempDir(t)
	dbtest.InitDB(t, filepath.Join(dir, "xs-ui.db"))
	t.Setenv("XSUI_SINGBOX_CONFIG_PATH", filepath.Join(dir, "singbox-config.json"))
	previousApply := singboxApply
	previousInstalled := singboxInstalled
	singboxApply = func([]byte) error { return nil }
	singboxInstalled = func() bool { return true }
	t.Cleanup(func() {
		singboxApply = previousApply
		singboxInstalled = previousInstalled
	})
}

func TestAddInboundRejectsDuplicatePort(t *testing.T) {
	initSingboxServiceTest(t)
	svc := &SingboxService{}
	if _, err := svc.AddInbound(&model.SingboxInbound{Tag: "first", Protocol: "socks", Port: 1080}); err != nil {
		t.Fatalf("first inbound: %v", err)
	}
	_, err := svc.AddInbound(&model.SingboxInbound{Tag: "second", Protocol: "socks", Port: 1080})
	if err == nil || !strings.Contains(err.Error(), "port 1080 is already used") {
		t.Fatalf("err = %v, want the duplicate-port rejection", err)
	}
}

func TestAddInboundRollsBackWhenApplyFails(t *testing.T) {
	initSingboxServiceTest(t)
	singboxApply = func([]byte) error { return errors.New("core refused") }
	svc := &SingboxService{}
	if _, err := svc.AddInbound(&model.SingboxInbound{Tag: "rollback", Protocol: "socks", Port: 1081}); err == nil {
		t.Fatal("a failed apply must surface")
	}
	var count int64
	if err := database.GetDB().Model(&model.SingboxInbound{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("inbound rows = %d, want the failed row rolled back", count)
	}
}

func TestAddInboundRejectsPortOwnedByXray(t *testing.T) {
	initSingboxServiceTest(t)
	if err := database.GetDB().Create(&model.Inbound{Tag: "xray-443", Protocol: model.VLESS, Port: 443, Enable: true}).Error; err != nil {
		t.Fatalf("seed xray inbound: %v", err)
	}
	_, err := (&SingboxService{}).AddInbound(&model.SingboxInbound{Tag: "sb-443", Protocol: "socks", Port: 443})
	if err == nil || !strings.Contains(err.Error(), "already used by an xray inbound") {
		t.Fatalf("err = %v, want the xray port-conflict rejection", err)
	}
}

func TestApplyRendersEnabledInboundsIntoConfig(t *testing.T) {
	initSingboxServiceTest(t)
	var captured string
	singboxApply = func(data []byte) error {
		captured = string(data)
		return nil
	}
	svc := &SingboxService{}
	if _, err := svc.AddInbound(&model.SingboxInbound{Tag: "socks-in", Protocol: "socks", Port: 1082}); err != nil {
		t.Fatalf("add inbound: %v", err)
	}
	if !strings.Contains(captured, `"tag": "socks-in"`) || !strings.Contains(captured, `"listen_port": 1082`) {
		t.Fatalf("generated config missing the inbound:\n%s", captured)
	}
}

func TestAddClientRequiresProtocolCredential(t *testing.T) {
	initSingboxServiceTest(t)
	inbound := model.SingboxInbound{Tag: "anytls", Protocol: "anytls", Port: 20443, Security: "tls", Enable: true}
	if err := database.GetDB().Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	_, err := (&SingboxService{}).AddClient(&model.SingboxClient{InboundId: inbound.Id, Name: "alice"})
	if err == nil || !strings.Contains(err.Error(), "need a password") {
		t.Fatalf("err = %v, want the missing-password rejection", err)
	}
}

func TestEffectiveRoutesMergesTCPSingboxFrontDomains(t *testing.T) {
	initSingboxServiceTest(t)
	db := database.GetDB()
	if err := db.Create(&model.SingboxInbound{Tag: "tcp", Protocol: "anytls", Port: 20443, FrontDomain: "anytls.example.com", Enable: true}).Error; err != nil {
		t.Fatalf("seed tcp inbound: %v", err)
	}
	if err := db.Create(&model.SingboxInbound{Tag: "quic", Protocol: "hysteria2", Port: 20444, FrontDomain: "hy.example.com", Enable: true}).Error; err != nil {
		t.Fatalf("seed quic inbound: %v", err)
	}
	if err := db.Create(&model.SingboxInbound{Tag: "ip", Protocol: "anytls", Port: 20445, Listen: "127.0.0.1", FrontDomain: "203.0.113.9", Enable: true}).Error; err != nil {
		t.Fatalf("seed ip inbound: %v", err)
	}

	routes, err := (&NginxService{}).EffectiveRoutes()
	if err != nil {
		t.Fatalf("EffectiveRoutes: %v", err)
	}
	if len(routes) != 1 {
		t.Fatalf("routes = %#v, want only the TCP inbound", routes)
	}
	if routes[0].Domain != "anytls.example.com" || routes[0].Backend != "127.0.0.1:20443" {
		t.Fatalf("route = %#v", routes[0])
	}
}

func TestSaveFrontRejectsMissingCertificate(t *testing.T) {
	initSingboxServiceTest(t)
	front := DefaultFront()
	front.Enable = true
	front.InternalTLSPort = 8443
	if _, err := (&NginxService{}).SaveFront(&front); err == nil {
		t.Fatal("enabling the 443 front without a certificate must fail")
	}
	var count int64
	if err := database.GetDB().Model(&model.NginxFront{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("front rows = %d, want nothing saved", count)
	}
}
