package sub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func jsonSubStream(t *testing.T, inbound *model.Inbound, client model.Client) (map[string]any, string) {
	t.Helper()
	configs := NewSubJsonService("", "", "", "", nil).getConfig(&SubService{address: "sub.example.com"}, inbound, client, "sub.example.com")
	if len(configs) == 0 {
		t.Fatal("no JSON config for the inbound")
	}
	var parsed struct {
		Outbounds []struct {
			StreamSettings map[string]any `json:"streamSettings"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(configs[0], &parsed); err != nil || len(parsed.Outbounds) == 0 {
		t.Fatalf("config is not usable: %v\n%s", err, configs[0])
	}
	return parsed.Outbounds[0].StreamSettings, string(configs[0])
}

// An inbound saved through the API keeps the blocks of a security or transport it no longer
// uses, and xray-core reads names in any case; neither may carry server keys to a client.
func TestJSONClientStreamHoldsOnlyTheActiveBlocks(t *testing.T) {
	inbound := &model.Inbound{
		Listen: "203.0.113.1", Port: 443, Protocol: model.VLESS,
		Settings: `{"clients":[{"id":"11111111-2222-4333-8444-555555555555","email":"user@example.test"}]}`,
		StreamSettings: `{"network":"xhttp","security":"none",
			"tlsSettings":{"serverName":"tls.example.test","certificates":[{"certificate":["SERVER-TLS"],"key":["SERVER-TLS"]}]},
			"realitySettings":{"privateKey":"SERVER-REALITY","mldsa65Seed":"SERVER-REALITY","target":"x:443","serverNames":["r.example.test"],"shortIds":["ab12"],"settings":{"publicKey":"pub","fingerprint":"chrome"}},
			"xdriveSettings":{"service":"s3","remoteFolder":"SERVER-XDRIVE","secrets":["SERVER-XDRIVE"]},
			"hysteriaSettings":{"version":2,"auth":"SERVER-HYSTERIA"},
			"xhttpSettings":{"path":"/x"},
			"finalmask":{"tcp":[{"type":"sudoku","settings":{"password":"shared"}}]}}`,
	}
	client := model.Client{Email: "user@example.test", ID: "11111111-2222-4333-8444-555555555555"}

	stream, raw := jsonSubStream(t, inbound, client)
	for _, secret := range []string{"SERVER-TLS", "SERVER-REALITY", "SERVER-XDRIVE", "SERVER-HYSTERIA"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("JSON subscription carries the server-only value %q:\n%s", secret, raw)
		}
	}
	if stream["network"] != "xhttp" || stream["security"] != "none" {
		t.Fatalf("active transport/security changed: %#v", stream)
	}
	xhttp, _ := stream["xhttpSettings"].(map[string]any)
	if xhttp == nil || xhttp["path"] != "/x" {
		t.Fatalf("active xhttpSettings missing: %#v", stream["xhttpSettings"])
	}
	for _, key := range []string{"tlsSettings", "realitySettings", "xdriveSettings", "hysteriaSettings"} {
		if _, ok := stream[key]; ok {
			t.Fatalf("inactive %s block leaked to the client: %#v", key, stream[key])
		}
	}
	if stream["finalmask"] == nil {
		t.Fatal("the active finalmask is missing")
	}
}

func TestJSONClientStreamKeepsActiveSecurityBlock(t *testing.T) {
	inbound := &model.Inbound{
		Listen: "203.0.113.1", Port: 443, Protocol: model.VLESS,
		Settings: `{"clients":[{"id":"11111111-2222-4333-8444-555555555555","email":"user@example.test"}]}`,
		StreamSettings: `{"network":"tcp","security":"tls","tlsSettings":{"serverName":"tls.example.test","certificates":[{"certificate":["SERVER-TLS"],"key":["SERVER-TLS"]}],"settings":{"fingerprint":"chrome"}},
			"realitySettings":{"privateKey":"SERVER-REALITY","settings":{"publicKey":"pub"}}}`,
	}
	client := model.Client{Email: "user@example.test", ID: "11111111-2222-4333-8444-555555555555"}

	stream, raw := jsonSubStream(t, inbound, client)
	tls, _ := stream["tlsSettings"].(map[string]any)
	if tls == nil || tls["serverName"] != "tls.example.test" {
		t.Fatalf("active tlsSettings missing: %#v", stream["tlsSettings"])
	}
	if _, ok := stream["realitySettings"]; ok {
		t.Fatalf("inactive realitySettings leaked: %#v", stream["realitySettings"])
	}
	if strings.Contains(raw, "SERVER-REALITY") {
		t.Fatalf("JSON subscription carries the REALITY private key:\n%s", raw)
	}
}

func TestJSONHysteriaStreamStripsServerOnlySettings(t *testing.T) {
	svc := NewSubJsonService("", "", "", "", nil)
	stream := svc.streamData(`{"network":"hysteria","security":"tls","hysteriaSettings":{"version":2,"auth":"a","masquerade":{"type":"file","dir":"/etc"},"udpIdleTimeout":60},"tlsSettings":{"serverName":"hy.example.test"}}`, "")
	hy, _ := stream["hysteriaSettings"].(map[string]any)
	if hy == nil || hy["auth"] != "a" {
		t.Fatalf("hysteriaSettings = %#v, want client fields kept", stream["hysteriaSettings"])
	}
	for _, key := range []string{"masquerade", "udpIdleTimeout"} {
		if _, ok := hy[key]; ok {
			t.Fatalf("hysteriaSettings.%s = %#v, want the server-only key dropped", key, hy[key])
		}
	}
}

func TestClashStreamHoldsOnlyTheActiveBlocks(t *testing.T) {
	stream := (&SubClashService{}).streamData(`{"network":"ws","security":"none",
		"wsSettings":{"path":"/ws"},
		"realitySettings":{"privateKey":"SERVER-REALITY","settings":{"publicKey":"pub"}},
		"tlsSettings":{"serverName":"tls.example.test"}}`)
	if stream["network"] != "ws" || stream["security"] != "none" {
		t.Fatalf("active transport/security changed: %#v", stream)
	}
	ws, _ := stream["wsSettings"].(map[string]any)
	if ws == nil || ws["path"] != "/ws" {
		t.Fatalf("active wsSettings missing: %#v", stream["wsSettings"])
	}
	for _, key := range []string{"realitySettings", "tlsSettings"} {
		if _, ok := stream[key]; ok {
			t.Fatalf("inactive %s block leaked to Clash: %#v", key, stream[key])
		}
	}
}
