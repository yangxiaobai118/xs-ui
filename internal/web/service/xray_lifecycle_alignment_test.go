package service

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/util/json_util"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

func rawJSON(value string) json_util.RawMessage {
	return json_util.RawMessage(value)
}

func TestExpectedXrayListenersDeriveStartupSockets(t *testing.T) {
	cfg := &xray.Config{InboundConfigs: []xray.InboundConfig{
		{Tag: "vless", Protocol: "vless", Listen: rawJSON(`"127.0.0.1"`), Port: 10443, StreamSettings: rawJSON(`{"network":"tcp"}`)},
		{Tag: "ss", Protocol: "shadowsocks", Listen: rawJSON(`"127.0.0.1"`), Port: 10444, Settings: rawJSON(`{"network":"tcp,udp"}`)},
		{Tag: "socks", Protocol: "socks", Listen: rawJSON(`"127.0.0.1"`), Port: 10445, Settings: rawJSON(`{"udp":true}`), StreamSettings: rawJSON(`{"network":"tcp"}`)},
		{Tag: "h3", Protocol: "vless", Listen: rawJSON(`"127.0.0.1"`), Port: 10446, StreamSettings: rawJSON(`{"network":"xhttp","security":"tls","tlsSettings":{"alpn":["h3"]}}`)},
		{Tag: "tun", Protocol: "tun", Listen: rawJSON(`"127.0.0.1"`), Port: 10447},
		{Tag: "xdrive", Protocol: "vless", Listen: rawJSON(`"127.0.0.1"`), Port: 10448, StreamSettings: rawJSON(`{"network":"tcp","method":"xdrive"}`)},
	}}

	byTag := map[string]xrayExpectedListener{}
	for _, listener := range expectedXrayListeners(cfg) {
		byTag[listener.tag] = listener
	}
	tests := []struct {
		tag      string
		wantTCP  bool
		wantUDP  bool
		wantSeen bool
	}{
		{tag: "vless", wantTCP: true, wantSeen: true},
		{tag: "ss", wantTCP: true, wantUDP: true, wantSeen: true},
		{tag: "socks", wantTCP: true, wantSeen: true},
		{tag: "h3", wantUDP: true, wantSeen: true},
		{tag: "tun"},
		{tag: "xdrive"},
	}
	for _, tc := range tests {
		listener, seen := byTag[tc.tag]
		if seen != tc.wantSeen {
			t.Fatalf("listener %s seen=%t, want %t", tc.tag, seen, tc.wantSeen)
		}
		if seen && (listener.tcp != tc.wantTCP || listener.udp != tc.wantUDP) {
			t.Fatalf("listener %s transports tcp=%t udp=%t, want tcp=%t udp=%t", tc.tag, listener.tcp, listener.udp, tc.wantTCP, tc.wantUDP)
		}
	}
}

func TestParseXrayAPISpecAndListenerProof(t *testing.T) {
	cfg := &xray.Config{
		API: rawJSON(`{"tag":"api","services":["StatsService","HandlerService"]}`),
		InboundConfigs: []xray.InboundConfig{
			{Tag: "api", Port: 10085},
			{Tag: "vless", Port: 443},
		},
	}
	spec := parseXrayAPISpec(cfg)
	if spec.port != 10085 || !spec.hasStats || !spec.hasHandler || spec.handlerTag != "vless" {
		t.Fatalf("API spec = %+v, want port=10085 stats handler handlerTag=vless", spec)
	}
	if empty := parseXrayAPISpec(&xray.Config{}); empty.port != 0 || empty.hasStats || empty.hasHandler {
		t.Fatalf("empty API spec = %+v", empty)
	}

	want := xrayExpectedListener{tag: "vless", listen: "127.0.0.1", port: 443, tcp: true}
	owned := []xray.OwnedSocket{{Network: "tcp", LocalIP: netip.MustParseAddr("127.0.0.1"), LocalPort: 443, Listening: true}}
	if missing := missingExpectedListener(owned, []xrayExpectedListener{want}); missing != "" {
		t.Fatalf("owned tcp listener rejected: %s", missing)
	}
	owned[0].LocalIP = netip.MustParseAddr("127.0.0.2")
	if missing := missingExpectedListener(owned, []xrayExpectedListener{want}); missing != "tcp listener 127.0.0.1:443 (vless) not bound by child" {
		t.Fatalf("foreign listener error = %q", missing)
	}
	owned[0] = xray.OwnedSocket{Network: "udp", LocalIP: netip.MustParseAddr("127.0.0.1"), LocalPort: 443, Listening: true}
	if missing := missingExpectedListener(owned, []xrayExpectedListener{want}); !strings.Contains(missing, "tcp listener") {
		t.Fatalf("tcp missing behind udp owner = %q", missing)
	}
}

func TestSanitizeXrayDiagnosticRedactsSecrets(t *testing.T) {
	if got := sanitizeXrayDiagnostic("open config password=secret"); got != "Xray process failed (details redacted)" {
		t.Fatalf("secret diagnostic = %q", got)
	}
	if got := sanitizeXrayDiagnostic("first line\nsecond line"); got != "first line" {
		t.Fatalf("multiline diagnostic = %q", got)
	}
	long := strings.Repeat("a", 200)
	if got := sanitizeXrayDiagnostic(long); len(got) != 180 {
		t.Fatalf("long diagnostic length = %d, want 180", len(got))
	}
}

func TestXrayLifecycleCandidateRejectionCooldown(t *testing.T) {
	cfg := &xray.Config{InboundConfigs: []xray.InboundConfig{{Tag: "vless", Port: 443}}}
	now := time.Unix(100, 0)
	lifecycle := &xrayLifecycle{}
	lifecycle.rejectCandidate(cfg, 7, false, true, now)
	if !lifecycle.deferCandidate(cfg, 7, true, now.Add(time.Second)) {
		t.Fatal("rejected candidate was admitted before its cooldown")
	}
	if lifecycle.deferCandidate(cfg, 8, true, now.Add(time.Second)) {
		t.Fatal("candidate rejection crossed a database generation")
	}
	if lifecycle.deferCandidate(cfg, 7, true, now.Add(2*time.Minute)) {
		t.Fatal("rejected candidate stayed deferred after cooldown")
	}

	lifecycle.rejectCandidate(cfg, 7, true, true, now)
	for range 3 {
		lifecycle.rejectCandidate(cfg, 7, true, true, now)
	}
	if !lifecycle.deferCandidate(cfg, 7, true, now.Add(2*time.Minute)) {
		t.Fatal("restored core did not quarantine a repeatedly failing candidate")
	}
	lifecycle.clearCandidateRejection()
	if lifecycle.deferCandidate(cfg, 7, true, now.Add(2*time.Minute)) {
		t.Fatal("accepted candidate kept its rejection")
	}
}

func TestXrayLifecycleBuildFailureCooldownTracksConfigChanges(t *testing.T) {
	lifecycle := &xrayLifecycle{configEpoch: 1}
	now := time.Unix(100, 0)
	lifecycle.recordBuildFailure(context.DeadlineExceeded, 3, 1, now)
	if _, deferred := lifecycle.deferBeforeBuild(3, now.Add(time.Second)); !deferred {
		t.Fatal("transient build failure was not deferred")
	}
	if _, deferred := lifecycle.deferBeforeBuild(4, now.Add(time.Second)); deferred {
		t.Fatal("build failure crossed a database generation")
	}
	lifecycle.noteConfigChange()
	if _, deferred := lifecycle.deferBeforeBuild(3, now.Add(time.Second)); deferred {
		t.Fatal("build failure outlived a later config change")
	}
}

func TestRetainsPriorXrayConfigRequiresAdditiveAuthorization(t *testing.T) {
	prior := &xray.Config{InboundConfigs: []xray.InboundConfig{
		{Tag: "a", Protocol: "vless", Port: 10001, Settings: rawJSON(`{}`)},
		{Tag: "b", Protocol: "vless", Port: 10002, Settings: rawJSON(`{}`)},
	}}
	desired := &xray.Config{InboundConfigs: []xray.InboundConfig{
		{Tag: "a", Protocol: "vless", Port: 10001, Settings: rawJSON(`{}`)},
		{Tag: "b", Protocol: "vless", Port: 10002, Settings: rawJSON(`{}`)},
		{Tag: "c", Protocol: "vless", Port: 10003, Settings: rawJSON(`{}`)},
	}}
	if !retainsPriorXrayConfig(desired, prior) {
		t.Fatal("additive desired config did not retain the prior inbounds")
	}

	revoked := *desired
	revoked.InboundConfigs = append([]xray.InboundConfig(nil), desired.InboundConfigs...)
	revoked.InboundConfigs[0].Port = 10009
	if retainsPriorXrayConfig(&revoked, prior) {
		t.Fatal("altered prior inbound was treated as retained")
	}

	same := &xray.Config{InboundConfigs: append([]xray.InboundConfig(nil), prior.InboundConfigs...)}
	if retainsPriorXrayConfig(same, prior) {
		t.Fatal("non-additive config was treated as recovery")
	}
}
