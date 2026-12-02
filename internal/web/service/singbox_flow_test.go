package service

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestValidateClientForProtocolVLESSFlow(t *testing.T) {
	tlsInbound := &model.SingboxInbound{Protocol: "vless", Security: "tls"}
	plainInbound := &model.SingboxInbound{Protocol: "vless", Security: "none"}
	realityInbound := &model.SingboxInbound{Protocol: "vless", Security: "reality"}
	trojanInbound := &model.SingboxInbound{Protocol: "trojan", Security: "tls"}

	cases := []struct {
		name    string
		inbound *model.SingboxInbound
		flow    string
		wantErr string
	}{
		{"no flow", tlsInbound, "", ""},
		{"vision with tls", tlsInbound, "xtls-rprx-vision", ""},
		{"vision with reality", realityInbound, "xtls-rprx-vision", ""},
		{"vision without tls", plainInbound, "xtls-rprx-vision", "requires TLS or Reality"},
		{"vision on trojan", trojanInbound, "xtls-rprx-vision", "only supported for vless"},
		{"unknown flow", tlsInbound, "xtls-rprx-direct", "unsupported vless flow"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			client := &model.SingboxClient{Name: "alice", UUID: "00000000-0000-0000-0000-000000000001", Password: "pw", Flow: testCase.flow}
			err := validateClientForProtocol(testCase.inbound, client)
			if testCase.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, testCase.wantErr)
			}
		})
	}
}
