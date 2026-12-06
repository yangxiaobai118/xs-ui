package singbox

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestBuildLinksAnyTLSUsesFrontDomainAsSNI(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 7, Tag: "a", Protocol: "anytls", Port: 20443, Security: "tls", FrontDomain: "vpn.example.com"}
	clients := []model.SingboxClient{{Id: 3, InboundId: 7, Name: "alice", Password: "pw", Enable: true}}

	links := BuildLinks(inbound, clients, "")
	if len(links) != 1 {
		t.Fatalf("links = %#v, want one", links)
	}
	parsed, err := url.Parse(links[0].Link)
	if err != nil {
		t.Fatalf("link is not a URL: %v", err)
	}
	if parsed.Scheme != "anytls" || parsed.User.String() != "pw" || parsed.Host != "vpn.example.com:20443" {
		t.Fatalf("anytls link = %s", links[0].Link)
	}
	if parsed.Query().Get("sni") != "vpn.example.com" {
		t.Fatalf("sni = %q", parsed.Query().Get("sni"))
	}
	if parsed.Fragment != "a" {
		t.Fatalf("fragment = %q", parsed.Fragment)
	}
}

func TestBuildLinksHysteria2CarriesObfs(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 8, Tag: "h", Protocol: "hysteria2", Port: 20444, Security: "tls", Sni: "hy.example.com", ObfsType: "salamander", ObfsPassword: "mask"}
	clients := []model.SingboxClient{{Id: 4, InboundId: 8, Name: "bob", Password: "hunter2", Enable: true}}

	links := BuildLinks(inbound, clients, "203.0.113.9")
	if len(links) != 1 {
		t.Fatalf("links = %#v", links)
	}
	parsed, err := url.Parse(links[0].Link)
	if err != nil {
		t.Fatalf("link is not a URL: %v", err)
	}
	query := parsed.Query()
	if parsed.Host != "203.0.113.9:20444" || query.Get("sni") != "hy.example.com" {
		t.Fatalf("hysteria2 link = %s", links[0].Link)
	}
	if query.Get("obfs") != "salamander" || query.Get("obfs-password") != "mask" {
		t.Fatalf("obfs params = %#v", query)
	}
}

func TestBuildLinksShadowsocksEncodesUserinfo(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 9, Tag: "ss", Protocol: "shadowsocks", Port: 8388, Method: "aes-256-gcm", Password: "secret", Enable: true}
	clients := []model.SingboxClient{{Id: 5, InboundId: 9, Name: "ss", Enable: true}}

	links := BuildLinks(inbound, clients, "198.51.100.7")
	if len(links) != 1 {
		t.Fatalf("links = %#v", links)
	}
	want := "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:secret")) + "@198.51.100.7:8388#ss"
	if links[0].Link != want {
		t.Fatalf("ss link = %q, want %q", links[0].Link, want)
	}
}

func TestBuildLinksSkipsDisabledClients(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 10, Tag: "a", Protocol: "anytls", Port: 1, Security: "tls"}
	clients := []model.SingboxClient{{Id: 6, Name: "off", Password: "x", Enable: false}}

	if links := BuildLinks(inbound, clients, ""); len(links) != 0 {
		t.Fatalf("disabled client produced links: %#v", links)
	}
}

func TestBuildLinksShadowTLSUsesOutboundJSON(t *testing.T) {
	inbound := &model.SingboxInbound{Id: 11, Tag: "stls", Protocol: "shadowtls", Port: 443, Version: "3"}
	clients := []model.SingboxClient{{Id: 7, InboundId: 11, Name: "carol", Password: "pw", Enable: true}}

	links := BuildLinks(inbound, clients, "203.0.113.10")
	if len(links) != 1 {
		t.Fatalf("links = %#v", links)
	}
	var outbound map[string]any
	if err := json.Unmarshal([]byte(links[0].Link), &outbound); err != nil {
		t.Fatalf("shadowtls link is not JSON: %v", err)
	}
	if outbound["type"] != "shadowtls" || outbound["server"] != "203.0.113.10" || outbound["server_port"] != float64(443) {
		t.Fatalf("outbound = %#v", outbound)
	}
}

func TestBuildLinksEscapesSpacesInFragment(t *testing.T) {
	inbound := &model.SingboxInbound{Tag: "US Reality", Protocol: "anytls", Port: 443, Security: "tls", FrontDomain: "203.0.113.9"}
	clients := []model.SingboxClient{{Name: "alice", Password: "pw", Enable: true}}
	links := BuildLinks(inbound, clients, "")
	if len(links) != 1 {
		t.Fatalf("links = %#v", links)
	}
	if !strings.Contains(links[0].Link, "#US%20Reality") {
		t.Fatalf("fragment not percent-encoded: %s", links[0].Link)
	}
	if strings.Contains(links[0].Link, "#US+Reality") {
		t.Fatalf("fragment kept QueryEscape plus: %s", links[0].Link)
	}
}
