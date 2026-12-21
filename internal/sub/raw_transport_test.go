package sub

import "testing"

func TestApplyTransportRawEqualsTCP(t *testing.T) {
	stream := map[string]any{
		"rawSettings": map[string]any{"header": map[string]any{"type": "none"}},
	}
	proxy := map[string]any{}
	var svc SubClashService
	if !svc.applyTransport(proxy, "raw", stream) {
		t.Fatal("raw transport was rejected")
	}
	if proxy["network"] != "tcp" {
		t.Fatalf("clash network = %v, want tcp", proxy["network"])
	}
}

func TestApplyShareNetworkParamsRaw(t *testing.T) {
	stream := map[string]any{
		"rawSettings": map[string]any{
			"header": map[string]any{
				"type": "http",
				"request": map[string]any{
					"path":    []any{"/raw"},
					"headers": map[string]any{"Host": []any{"raw.example.com"}},
				},
			},
		},
	}
	params := map[string]string{}
	applyShareNetworkParams(stream, "raw", params)
	if params["headerType"] != "http" || params["path"] != "/raw" || params["host"] != "raw.example.com" {
		t.Fatalf("raw share params = %#v", params)
	}
}
