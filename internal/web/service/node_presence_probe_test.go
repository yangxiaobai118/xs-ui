package service

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func TestProbePresenceParsesNodeOnlineReport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(xray.NodeOnlineHeader) != xray.NodeOnlineVersion {
			t.Errorf("node online header = %q", r.Header.Get(xray.NodeOnlineHeader))
		}
		w.Header().Set(xray.NodeOnlineHeader, xray.NodeOnlineVersion)
		_, _ = w.Write([]byte(`{"success":true,"obj":{"panelGuid":"peer","panelVersion":"v1","xray":{"version":"26.1","state":"running"}},"nodeOnline":{"hosts":{"peer":{"ageMs":10,"emails":["alice@example.com"],"active":["in-443"],"coverage":true}}}}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := (&NodeService{}).ProbePresence(context.Background(), &model.Node{
		Scheme: u.Scheme, Address: host, Port: port, AllowPrivateAddress: true,
	})
	if err != nil {
		t.Fatalf("ProbePresence: %v", err)
	}
	if !patch.SupportsOnline || patch.Online == nil || patch.OnlineReportBytes == 0 {
		t.Fatalf("online report missing: %+v", patch)
	}
	hostReport, ok := patch.Online.Hosts["peer"]
	if !ok || len(hostReport.Emails) != 1 || hostReport.Emails[0] != "alice@example.com" {
		t.Fatalf("online host report = %+v", patch.Online.Hosts)
	}
	if !strings.Contains(strings.Join(hostReport.Active, ","), "in-443") {
		t.Fatalf("active inbound report = %v", hostReport.Active)
	}
}
