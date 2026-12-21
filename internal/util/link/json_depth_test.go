package link

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseVMessRejectsDeepJSON(t *testing.T) {
	deep := strings.Repeat("[", 20) + strings.Repeat("]", 20)
	payload := `{"v":"2","ps":"deep","add":"1.2.3.4","port":443,"id":"11111111-2222-4333-8444-555555555555","net":"tcp","extra":` + deep + `}`
	link := "vmess://" + base64.StdEncoding.EncodeToString([]byte(payload))
	if _, err := ParseLink(link); err == nil || !strings.Contains(err.Error(), "nesting") {
		t.Fatalf("deep vmess JSON error = %v, want nesting error", err)
	}
}

func TestCheckJSONDepthAllowsNormalNesting(t *testing.T) {
	if err := checkJSONDepth([]byte(`{"a":[{"b":1}]}`), maxLinkJSONDepth); err != nil {
		t.Fatalf("normal JSON rejected: %v", err)
	}
}
