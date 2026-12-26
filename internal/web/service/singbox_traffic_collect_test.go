package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestSingboxCollectTrafficRecordsSingboxInboundType(t *testing.T) {
	initSingboxServiceTest(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[{
			"id":"conn-collect",
			"metadata":{"type":"vless/sb-vless"},
			"upload":10,
			"download":20
		}]}`))
	}))
	defer server.Close()
	t.Setenv("XSUI_SINGBOX_STATS_LISTEN", strings.TrimPrefix(server.URL, "http://"))

	db := database.GetDB()
	rec := model.ClientRecord{Email: "traffic@example.com", TotalGB: 0, Enable: true}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	ct := xray.ClientTraffic{Email: rec.Email, Enable: true}
	if err := db.Create(&ct).Error; err != nil {
		t.Fatalf("seed client traffic: %v", err)
	}
	inbound := model.SingboxInbound{Tag: "sb-vless", Protocol: "vless", Port: 21212, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	client := model.SingboxClient{InboundId: inbound.Id, Name: rec.Email, Enable: true}
	if err := db.Create(&client).Error; err != nil {
		t.Fatalf("seed singbox client: %v", err)
	}

	(&SingboxService{}).CollectTraffic()

	var gotClient model.SingboxClient
	if err := db.First(&gotClient, client.Id).Error; err != nil {
		t.Fatalf("read singbox client: %v", err)
	}
	if gotClient.Up != 10 || gotClient.Down != 20 {
		t.Fatalf("singbox client traffic = %d/%d, want 10/20", gotClient.Up, gotClient.Down)
	}
	var gotShared xray.ClientTraffic
	if err := db.First(&gotShared, ct.Id).Error; err != nil {
		t.Fatalf("read shared traffic: %v", err)
	}
	if gotShared.Up != 10 || gotShared.Down != 20 {
		t.Fatalf("shared client traffic = %d/%d, want 10/20", gotShared.Up, gotShared.Down)
	}
}

func TestSingboxCollectTrafficMarksOnlineClients(t *testing.T) {
	initSingboxServiceTest(t)
	previousProcess, previousResult := xrayState.snapshot()
	xrayState.replace(xray.NewTestProcess(nil, ""))
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process = previousProcess
		xrayState.result = previousResult
		xrayState.mu.Unlock()
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[{
			"id":"conn-online",
			"metadata":{"user":"online@example.com"},
			"upload":0,
			"download":0
		}]}`))
	}))
	defer server.Close()
	t.Setenv("XSUI_SINGBOX_STATS_LISTEN", strings.TrimPrefix(server.URL, "http://"))

	db := database.GetDB()
	rec := model.ClientRecord{Email: "online@example.com", Enable: true}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	inbound := model.SingboxInbound{Tag: "sb-online", Protocol: "vless", Port: 21213, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: rec.Email, Enable: true}).Error; err != nil {
		t.Fatalf("seed singbox client: %v", err)
	}

	(&SingboxService{}).CollectTraffic()

	online := (&InboundService{}).GetOnlineClients()
	found := false
	for _, email := range online {
		if email == rec.Email {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("sing-box online client not reported: %v", online)
	}
}

func TestSingboxCollectTrafficMapsInboundFallbackOnlineClients(t *testing.T) {
	initSingboxServiceTest(t)
	previousProcess, previousResult := xrayState.snapshot()
	xrayState.replace(xray.NewTestProcess(nil, ""))
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process = previousProcess
		xrayState.result = previousResult
		xrayState.mu.Unlock()
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[{
			"id":"conn-fallback",
			"metadata":{"type":"vless/sb-fallback"},
			"upload":0,
			"download":0
		}]}`))
	}))
	defer server.Close()
	t.Setenv("XSUI_SINGBOX_STATS_LISTEN", strings.TrimPrefix(server.URL, "http://"))

	db := database.GetDB()
	rec := model.ClientRecord{Email: "fallback@example.com", Enable: true}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("seed client record: %v", err)
	}
	inbound := model.SingboxInbound{Tag: "sb-fallback", Protocol: "vless", Port: 21214, Enable: true}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := db.Create(&model.SingboxClient{InboundId: inbound.Id, Name: rec.Email, Enable: true}).Error; err != nil {
		t.Fatalf("seed singbox client: %v", err)
	}

	(&SingboxService{}).CollectTraffic()

	online := (&InboundService{}).GetOnlineClients()
	found := false
	for _, email := range online {
		if email == rec.Email {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("sing-box inbound fallback online client not reported: %v", online)
	}
}
