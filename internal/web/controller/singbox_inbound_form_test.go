package controller

import (
	"net/url"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSingboxInboundAcceptsFormBody(t *testing.T) {
	values := url.Values{
		"protocol": {"vless"},
		"tag":      {"us2-reality"},
		"port":     {"20443"},
		"listen":   {"127.0.0.1"},
		"tlsId":    {"3"},
		"network":  {"tcp"},
		"security": {"tls"},
		"sniff":    {"true"},
	}
	inbound, ok := bindForm[model.SingboxInbound](t, values)
	if !ok {
		t.Fatal("form-encoded inbound was rejected")
	}
	if inbound.Protocol != "vless" || inbound.Tag != "us2-reality" || inbound.Port != 20443 {
		t.Fatalf("inbound = %+v", inbound)
	}
	if inbound.TlsId == nil || *inbound.TlsId != 3 {
		t.Fatalf("tlsId = %v", inbound.TlsId)
	}
	if !inbound.Sniff {
		t.Fatal("sniff was not bound")
	}
}
