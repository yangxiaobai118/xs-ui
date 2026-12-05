package nginx

import (
	"strings"
	"testing"
)

func TestRenderStreamForwardsUDP(t *testing.T) {
	d := frontFixture()
	d.Front.UDPPort = 443
	d.Front.UDPTarget = "127.0.0.1:22153"
	out, err := RenderStream(d)
	if err != nil {
		t.Fatalf("RenderStream: %v", err)
	}
	for _, want := range []string{"listen 443 udp;", "proxy_pass 127.0.0.1:22153;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stream config missing %q:\n%s", want, out)
		}
	}
}
