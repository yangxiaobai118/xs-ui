package service

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestSaveFrontRejectsMainContextExtraSites(t *testing.T) {
	front := &model.NginxFront{Mode: "http", ExtraSites: "server {\n    listen 80;\n}\nuser www-data;"}
	_, err := (&NginxService{}).SaveFront(front)
	if err == nil || !strings.Contains(err.Error(), `line 4: "user" is a main-context directive`) {
		t.Fatalf("SaveFront() error = %v, want the main-context rejection", err)
	}
}
