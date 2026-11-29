package sub

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func seedSingboxSub(t *testing.T, client model.SingboxClient) model.SingboxInbound {
	t.Helper()
	inbound := model.SingboxInbound{
		Tag: "anytls-" + client.Name, Protocol: "anytls", Port: 20443, Security: "tls",
		Sni: "vpn.example.com", FrontDomain: "vpn.example.com", Enable: true,
	}
	if err := database.GetDB().Create(&inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	client.InboundId = inbound.Id
	if err := database.GetDB().Create(&client).Error; err != nil {
		t.Fatalf("seed client: %v", err)
	}
	return inbound
}

func TestSingboxSubLinksSelectsClientsBySubId(t *testing.T) {
	initSubDB(t)
	seedSingboxSub(t, model.SingboxClient{Name: "alice", Password: "pw", SubId: "sub-1", Up: 11, Down: 22, Enable: true})
	seedSingboxSub(t, model.SingboxClient{Name: "bob", Password: "pw", SubId: "other", Enable: true})

	links, emails, _, traffic := (&SubService{}).singboxSubLinks("sub-1", "edge.example.com")
	if len(links) != 1 {
		t.Fatalf("links = %#v, want one", links)
	}
	if !strings.Contains(links[0], "anytls://pw@edge.example.com:20443") {
		t.Fatalf("link = %q", links[0])
	}
	if len(emails) != 1 || emails[0] != "alice" {
		t.Fatalf("emails = %#v", emails)
	}
	if traffic.Up != 11 || traffic.Down != 22 || !traffic.Enable {
		t.Fatalf("traffic = %#v", traffic)
	}
}

func TestSingboxSubLinksSkipsDisabledInbound(t *testing.T) {
	initSubDB(t)
	inbound := seedSingboxSub(t, model.SingboxClient{Name: "alice", Password: "pw", SubId: "sub-2", Enable: true})
	if err := database.GetDB().Model(&model.SingboxInbound{}).Where("id = ?", inbound.Id).Update("enable", false).Error; err != nil {
		t.Fatalf("disable inbound: %v", err)
	}

	links, _, _, _ := (&SubService{}).singboxSubLinks("sub-2", "edge.example.com")
	if len(links) != 0 {
		t.Fatalf("links = %#v, want none for a disabled inbound", links)
	}
}
