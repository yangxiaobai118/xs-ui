package singbox

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestVlessRealityLinkCarriesFingerprint(t *testing.T) {
	inbound := &model.SingboxInbound{
		Tag: "r", Protocol: "vless", Port: 443, Security: "reality",
		Sni: "www.bing.com", RealityPrivateKey: "PUBKEY", RealityShortIds: "ab12",
	}
	links := BuildLinks(inbound, []model.SingboxClient{{Name: "a", UUID: "u", Enable: true}}, "")
	if len(links) != 1 {
		t.Fatalf("links = %#v", links)
	}
	if !strings.Contains(links[0].Link, "fp=chrome") {
		t.Fatalf("reality link missing fingerprint: %s", links[0].Link)
	}
	if !strings.Contains(links[0].Link, "security=reality") {
		t.Fatalf("link security wrong: %s", links[0].Link)
	}
}
