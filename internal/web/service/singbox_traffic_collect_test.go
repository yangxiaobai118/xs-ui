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
