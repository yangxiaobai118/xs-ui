package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/crypto"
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

func TestClientSubscriptionDownloadRequiresAdminAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbDir := t.TempDir()
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))
	previous := global.GetSubServer()
	fake := &fakeSubDownloadServer{content: "dmxlc3M6Ly9leGFtcGxl"}
	global.SetSubServer(fake)
	t.Cleanup(func() { global.SetSubServer(previous) })

	db := database.GetDB()
	for _, tok := range []struct{ name, raw, scope string }{
		{"admin", "sub-admin-token", model.ApiScopeAdmin},
		{"monitor", "sub-monitor-token", model.ApiScopeMonitor},
		{"node-sync", "sub-sync-token", model.ApiScopeNodeSync},
	} {
		if err := db.Create(&model.ApiToken{
			Name: tok.name, Token: crypto.HashTokenSHA256(tok.raw), Enabled: true, Scope: tok.scope,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	engine := gin.New()
	engine.Use(sessions.Sessions("xs-ui", cookie.NewStore([]byte("subscription-download-test-key!!"))))
	auth := &APIController{}
	group := engine.Group("/panel/api", auth.checkAPIAuth, auth.enforceTokenScope)
	NewClientController(group.Group("/clients"))

	do := func(bearer string) *httptest.ResponseRecorder {
		target := "/panel/api/clients/subscription/download/abc123?format=standard"
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range []struct {
		name   string
		bearer string
		want   int
	}{
		{"anonymous", "", http.StatusNotFound},
		{"bad token", "nope", http.StatusUnauthorized},
		{"monitor token", "sub-monitor-token", http.StatusForbidden},
		{"node-sync token", "sub-sync-token", http.StatusForbidden},
		{"admin token", "sub-admin-token", http.StatusOK},
	} {
		if rec := do(tc.bearer); rec.Code != tc.want {
			t.Fatalf("%s status = %d body=%s, want %d", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
	rec := do("sub-admin-token")
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rec.Body.String(), fake.content) {
		t.Fatalf("admin response missing rendered content: %s", rec.Body.String())
	}
}
