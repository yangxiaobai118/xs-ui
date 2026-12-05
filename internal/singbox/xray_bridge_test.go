package singbox

import (
	"strings"
	"testing"
)

func TestMirrorXrayRoute(t *testing.T) {
	raw := `{
		"outbounds": [
			{"protocol": "freedom", "tag": "direct-xray"},
			{"protocol": "blackhole", "tag": "blocked-xray"}
		],
		"routing": {
			"rules": [
				{"outboundTag": "blocked-xray", "ip": ["geoip:private"]},
				{"outboundTag": "blocked-xray", "protocol": ["bittorrent"]},
				{"outboundTag": "direct-xray", "domain": ["geosite:cn", "full:example.com"], "port": "80,443,1000-2000"},
				{"outboundTag": "unmapped", "ip": ["geoip:private"]}
			]
		}
	}`
	outbounds, rules := MirrorXrayRoute(raw)
	if len(outbounds) != 2 {
		t.Fatalf("outbounds = %#v, want 2", outbounds)
	}
	if len(rules) != 3 {
		t.Fatalf("rules = %#v, want 3", rules)
	}
	first := rules[0].(map[string]any)
	if first["ip_is_private"] != true || first["outbound"] != "blocked-xray" {
		t.Fatalf("private rule = %#v", first)
	}
	second := rules[1].(map[string]any)
	if got := second["protocol"]; got == nil || !strings.Contains(got.([]string)[0], "bittorrent") {
		t.Fatalf("protocol rule = %#v", second)
	}
	third := rules[2].(map[string]any)
	if third["geosite"] == nil || third["domain"] == nil || third["port"] == nil {
		t.Fatalf("domain rule = %#v", third)
	}
}
