package service

import (
	"path/filepath"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestAddRouteKeepsHTTPKind(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))
	created, err := (&NginxService{}).AddRoute(&model.NginxRoute{
		Domain:    "site.example.com",
		Kind:      "http",
		Locations: `[{"path":"/xray","target":"http://127.0.0.1:55555","websocket":true}]`,
	})
	if err != nil {
		t.Fatalf("AddRoute: %v", err)
	}
	if created.Kind != "http" {
		t.Fatalf("Kind = %q, want http", created.Kind)
	}
}
