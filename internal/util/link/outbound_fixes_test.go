package link

import (
	"encoding/base64"
	"net/url"
	"testing"
)

func TestParseHysteria2UserpassKeepsPassword(t *testing.T) {
	res, err := ParseLink("hy2://user:pass@192.0.2.1:443?sni=example.com#node")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	stream, _ := res.Outbound["streamSettings"].(map[string]any)
	hy, _ := stream["hysteriaSettings"].(map[string]any)
	if hy["auth"] != "user:pass" {
		t.Fatalf("auth = %v, want user:pass", hy["auth"])
	}
}

func TestParseShadowsocksIPv6HostPort(t *testing.T) {
	user := base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:secret"))
	res, err := ParseLink("ss://" + user + "@[2001:db8::1]:8388#v6")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	settings, _ := res.Outbound["settings"].(map[string]any)
	servers, _ := settings["servers"].([]any)
	server, _ := servers[0].(map[string]any)
	if server["address"] != "2001:db8::1" || server["port"] != 8388 {
		t.Fatalf("server = %#v", server)
	}
}

func TestParseWireguardKeepsFinalmask(t *testing.T) {
	fm := url.QueryEscape(`{"udp":[{"type":"salamander","settings":{"password":"pw"}}]}`)
	res, err := ParseLink("wireguard://secret@192.0.2.1:51820?publickey=pub&fm=" + fm + "#wg")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	stream, _ := res.Outbound["streamSettings"].(map[string]any)
	if stream == nil || stream["finalmask"] == nil {
		t.Fatalf("finalmask missing: %#v", res.Outbound)
	}
}
