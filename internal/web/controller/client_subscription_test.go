package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/global"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/locale"
)

type fakeSubDownloadServer struct {
	gotSubID, gotFormat, gotURI, gotHost string
	content, wantErr                     string
}

func (f *fakeSubDownloadServer) GetCtx() context.Context { return context.Background() }

func (f *fakeSubDownloadServer) RenderSubscriptionDownload(subID, format, configuredURI, requestHost string) (string, error) {
	f.gotSubID, f.gotFormat, f.gotURI, f.gotHost = subID, format, configuredURI, requestHost
	return f.content, nil
}

func newClientDownloadRouter() *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	NewClientController(router.Group("/panel/api/clients"))
	return router
}

func TestClientSubscriptionDownloadRendersThroughThePanelOrigin(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	previous := global.GetSubServer()
	fake := &fakeSubDownloadServer{content: "dmxlc3M6Ly9leGFtcGxl"}
	global.SetSubServer(fake)
	t.Cleanup(func() { global.SetSubServer(previous) })

	req := httptest.NewRequest(http.MethodGet, "/panel/api/clients/subscription/download/abc123?format=json", nil)
	req.Host = "panel.example.test:30819"
	w := httptest.NewRecorder()
	newClientDownloadRouter().ServeHTTP(w, req)

	var env struct {
		Success bool
		Obj     struct{ Content string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v: %s", err, w.Body.String())
	}
	if !env.Success || env.Obj.Content != fake.content {
		t.Fatalf("response = %s, want the rendered content", w.Body.String())
	}
	if fake.gotSubID != "abc123" || fake.gotFormat != "json" || fake.gotHost != "panel.example.test" || fake.gotURI != "" {
		t.Fatalf("renderer got subID=%q format=%q uri=%q host=%q", fake.gotSubID, fake.gotFormat, fake.gotURI, fake.gotHost)
	}
}

func TestClientSubscriptionDownloadRefusesBadInput(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	previous := global.GetSubServer()
	global.SetSubServer(&fakeSubDownloadServer{content: "never"})
	t.Cleanup(func() { global.SetSubServer(previous) })

	for _, target := range []string{
		"/panel/api/clients/subscription/download/abc123?format=unknown",
		"/panel/api/clients/subscription/download/bad%20id",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "panel.example.test"
		w := httptest.NewRecorder()
		newClientDownloadRouter().ServeHTTP(w, req)
		var env struct{ Success bool }
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s: decode response: %v", target, err)
		}
		if env.Success {
			t.Fatalf("%s: request succeeded, want refused", target)
		}
	}
}
