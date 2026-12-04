package nginx

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestRenderHTTPProxiesWithUpstreamHost(t *testing.T) {
	front := model.NginxFront{
		Mode: "http", HTTPPort: 80, HTTPSPort: 443,
		CertFile: "/c.pem", KeyFile: "/k.pem",
		FallbackUpstr: "blog.example.com",
	}
	routes := []model.NginxRoute{{
		Domain: "site.test", Kind: "http", Enable: true, Backend: "blog.example.com",
	}}
	out, err := RenderHTTP(FrontData{Front: front, PanelPort: 2053, Routes: routes})
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	if strings.Contains(out, "proxy_set_header Host $host;") {
		t.Fatalf("upstream requests must send the upstream Host:\n%s", out)
	}
	if got := strings.Count(out, "proxy_set_header Host blog.example.com;"); got != 2 {
		t.Fatalf("upstream Host count = %d, want 2:\n%s", got, out)
	}
}
