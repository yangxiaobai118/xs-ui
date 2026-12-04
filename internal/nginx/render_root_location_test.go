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
	// The panel server owns one "location /"; the route's explicit root is the
	// other. The renderer must not add a second default root for the route.
	if got := strings.Count(out, "location / {"); got != 2 {
		t.Fatalf("root location count = %d, want 2:\n%s", got, out)
	}
	if !strings.Contains(out, "location /xray {") {
		t.Fatalf("xray location missing:\n%s", out)
	}
}
