package controller

import (
	"net/url"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSingboxClientAcceptsFormBody(t *testing.T) {
	values := url.Values{
		"inboundId": {"7"},
		"name":      {"alice"},
		"uuid":      {"00000000-0000-0000-0000-000000000001"},
		"flow":      {"xtls-rprx-vision"},
		"enable":    {"true"},
	}
	client, ok := bindForm[model.SingboxClient](t, values)
	if !ok {
		t.Fatal("form-encoded client was rejected")
	}
	if client.InboundId != 7 || client.Name != "alice" || client.Flow != "xtls-rprx-vision" {
		t.Fatalf("client = %+v", client)
	}
	if !client.Enable {
		t.Fatal("enable was not bound")
	}
}
