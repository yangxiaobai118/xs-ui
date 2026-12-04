package nginx

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestRenderHTTPKeepsOneRootLocation(t *testing.T) {
	d := frontFixture()
	d.Front.FallbackRoot = ""
	d.Routes = []model.NginxRoute{{
		Domain:    "site.example.com",
		Kind:      "http",
		Enable:    true,
		Locations: `[{"path":"/","target":"https://blog.example.com"},{"path":"/xray","target":"http://127.0.0.1:55555","websocket":true}]`,
	}}
	out, err := RenderHTTP(d)
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	// 80 redirect, panel, sub page and the route's explicit root own one each.
	// Without the fix the route server adds a fifth default root.
	if got := strings.Count(out, "location / {"); got != 4 {
		t.Fatalf("root location count = %d, want 4:\n%s", got, out)
	}
	if !strings.Contains(out, "location /xray {") {
		t.Fatalf("xray location missing:\n%s", out)
	}
}
