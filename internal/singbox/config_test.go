package singbox

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func decodeConfig(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("generated config is not JSON: %v", err)
	}
	return cfg
}

func inboundByTag(t *testing.T, cfg map[string]any, tag string) map[string]any {
	t.Helper()
	raw, ok := cfg["inbounds"].([]any)
	if !ok {
		t.Fatalf("config has no inbounds array")
	}
	for _, entry := range raw {
		inbound, ok := entry.(map[string]any)
		if ok && inbound["tag"] == tag {
			return inbound
		}
	}
	t.Fatalf("inbound %q not found", tag)
	return nil
}

func TestBuildConfigAnyTLSRendersUsersAndTLS(t *testing.T) {
	inbound := &model.SingboxInbound{
		Id: 1, Tag: "anytls-443", Protocol: "anytls", Enable: true,
		Listen: "127.0.0.1", Port: 20443, Security: "tls",
		Sni: "anytls.example.com", CertFile: "/etc/ssl/fullchain.pem", KeyFile: "/etc/ssl/key.pem",
	}
	clients := []model.SingboxClient{{InboundId: 1, Name: "alice", Password: "secret", Enable: true}}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, map[int][]model.SingboxClient{1: clients}, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}

	got := inboundByTag(t, decodeConfig(t, data), "anytls-443")
	want := map[string]any{
		"type":        "anytls",
		"tag":         "anytls-443",
		"listen":      "127.0.0.1",
		"listen_port": float64(20443),
		"users": []any{
			map[string]any{"name": "alice", "password": "secret"},
		},
		"tls": map[string]any{
			"enabled":          true,
			"server_name":      "anytls.example.com",
			"certificate_path": "/etc/ssl/fullchain.pem",
			"key_path":         "/etc/ssl/key.pem",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("anytls inbound mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestBuildConfigRealityVlessUsesHandshake(t *testing.T) {
	inbound := &model.SingboxInbound{
		Id: 2, Tag: "reality", Protocol: "vless", Enable: true,
		Port: 443, Security: "reality", Network: "tcp",
		Sni: "www.bing.com", RealityDest: "www.bing.com:443",
		RealityPrivateKey: "PRIVATE", RealityShortIds: "0123abcd, 4567",
	}
	clients := []model.SingboxClient{{InboundId: 2, Name: "bob", UUID: "uuid-bob", Flow: "xtls-rprx-vision", Enable: true}}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, map[int][]model.SingboxClient{2: clients}, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}

	got := inboundByTag(t, decodeConfig(t, data), "reality")
	tls, ok := got["tls"].(map[string]any)
	if !ok {
		t.Fatalf("reality inbound has no tls block: %#v", got)
	}
	reality, ok := tls["reality"].(map[string]any)
	if !ok {
		t.Fatalf("tls block has no reality section: %#v", tls)
	}
	if reality["private_key"] != "PRIVATE" || reality["short_id"] != "0123abcd" {
		t.Fatalf("reality keys = %#v", reality)
	}
	handshake, _ := reality["handshake"].(map[string]any)
	if handshake["server"] != "www.bing.com" || handshake["server_port"] != float64(443) {
		t.Fatalf("reality handshake = %#v", handshake)
	}
	users := got["users"].([]any)
	user := users[0].(map[string]any)
	if user["uuid"] != "uuid-bob" || user["flow"] != "xtls-rprx-vision" {
		t.Fatalf("vless user = %#v", user)
	}
}

func TestBuildConfigHysteria2ObfsAndBandwidth(t *testing.T) {
	inbound := &model.SingboxInbound{
		Id: 3, Tag: "hy2", Protocol: "hysteria2", Enable: true,
		Port: 20443, Security: "tls", CertFile: "/c.pem", KeyFile: "/k.pem",
		UpMbps: 100, DownMbps: 200, ObfsType: "salamander", ObfsPassword: "obfs",
	}
	clients := []model.SingboxClient{{InboundId: 3, Name: "carol", Password: "pw", Enable: true}}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, map[int][]model.SingboxClient{3: clients}, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}

	got := inboundByTag(t, decodeConfig(t, data), "hy2")
	if got["up_mbps"] != float64(100) || got["down_mbps"] != float64(200) {
		t.Fatalf("bandwidth = %#v", got)
	}
	obfs, _ := got["obfs"].(map[string]any)
	if obfs["type"] != "salamander" || obfs["password"] != "obfs" {
		t.Fatalf("obfs = %#v", obfs)
	}
}

func TestBuildConfigTunHasNoListener(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 4, Tag: "tun0", Protocol: "tun", Enable: true, TunAddress: "172.19.0.1/30"}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, nil, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	got := inboundByTag(t, decodeConfig(t, data), "tun0")
	if _, exists := got["listen"]; exists {
		t.Fatalf("tun inbound must not declare listen: %#v", got)
	}
	if got["stack"] != "system" || got["mtu"] != float64(9000) {
		t.Fatalf("tun defaults = %#v", got)
	}
}

func TestBuildConfigSkipsDisabledInbound(t *testing.T) {
	disabled := &model.SingboxInbound{Id: 5, Tag: "off", Protocol: "anytls", Enable: false, Port: 1}
	enabled := &model.SingboxInbound{Id: 6, Tag: "on", Protocol: "socks", Enable: true, Port: 1080}

	data, err := BuildConfig([]*model.SingboxInbound{disabled, enabled}, nil, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	cfg := decodeConfig(t, data)
	inbounds := cfg["inbounds"].([]any)
	if len(inbounds) != 1 {
		t.Fatalf("inbounds = %#v, want only the enabled one", inbounds)
	}
	if inboundByTag(t, cfg, "on")["type"] != "socks" {
		t.Fatalf("wrong inbound rendered")
	}
}

func TestBuildConfigRejectsIllegalProtocolSecurityPair(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 7, Tag: "bad", Protocol: "trojan", Enable: true, Port: 443, Security: "none"}

	if _, err := BuildConfig([]*model.SingboxInbound{inbound}, nil, Options{}); err == nil {
		t.Fatal("trojan without tls must be rejected before the core starts")
	}
}

func TestBuildConfigTLSAlpn(t *testing.T) {
	inbound := &model.SingboxInbound{
		Id: 30, Tag: "tls-alpn", Protocol: "anytls", Enable: true, Port: 20443, Security: "tls",
		Sni: "vpn.example.com", Alpn: "h2, http/1.1", CertFile: "/c.pem", KeyFile: "/k.pem",
	}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, nil, Options{})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	got := inboundByTag(t, decodeConfig(t, data), "tls-alpn")
	tls, _ := got["tls"].(map[string]any)
	if !reflect.DeepEqual(tls["alpn"], []any{"h2", "http/1.1"}) {
		t.Fatalf("alpn = %#v", tls["alpn"])
	}
}

func TestBuildConfigIncludesStatsEndpoints(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 12, Tag: "socks-in", Protocol: "socks", Enable: true, Port: 1080}
	clients := map[int][]model.SingboxClient{12: {{Id: 8, InboundId: 12, Name: "alice", Password: "pw", Enable: true}}}

	data, err := BuildConfig([]*model.SingboxInbound{inbound}, clients, Options{ClashPort: 9090, V2rayAPIListen: "127.0.0.1:10086"})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	cfg := decodeConfig(t, data)
	experimental, _ := cfg["experimental"].(map[string]any)
	clash, _ := experimental["clash_api"].(map[string]any)
	if clash["external_controller"] != "127.0.0.1:9090" {
		t.Fatalf("clash_api = %#v", clash)
	}
	v2ray, _ := experimental["v2ray_api"].(map[string]any)
	stats, _ := v2ray["stats"].(map[string]any)
	if v2ray["listen"] != "127.0.0.1:10086" || stats["enabled"] != true {
		t.Fatalf("v2ray_api = %#v", v2ray)
	}
	if !reflect.DeepEqual(stats["inbounds"], []any{"socks-in"}) || !reflect.DeepEqual(stats["users"], []any{"alice"}) {
		t.Fatalf("stats filters = %#v", stats)
	}
}
