package service

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSaveFrontRejectsMainContextExtraSites(t *testing.T) {
	front := &model.NginxFront{Mode: "http", ExtraSites: "server {\n    listen 80;\n}\nuser www-data;"}
	_, err := (&NginxService{}).SaveFront(front)
	if err == nil || !strings.Contains(err.Error(), `line 4: "user" is a main-context directive`) {
		t.Fatalf("SaveFront() error = %v, want the main-context rejection", err)
	}
}

func TestSaveFrontBackfillsTheFallbackFromCustomSites(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(testTempDir(t), "xs-ui.db"))
	front := &model.NginxFront{
		Mode:       "http",
		ExtraSites: "server {\n    listen 80;\n    location / { proxy_pass https://blog.example.com; }\n}",
	}
	saved, err := (&NginxService{}).SaveFront(front)
	if err != nil {
		t.Fatalf("SaveFront: %v", err)
	}
	if saved.FallbackUpstr != "https://blog.example.com" {
		t.Fatalf("FallbackUpstr = %q, want the custom site's proxy target", saved.FallbackUpstr)
	}
}
