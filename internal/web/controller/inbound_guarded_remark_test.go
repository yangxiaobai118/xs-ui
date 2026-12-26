package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/locale"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/session"
)

func TestInboundGuardedRemarkHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbDir := t.TempDir()
	t.Setenv("XSUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "xs-ui.db"))

	inbound := &model.Inbound{UserId: 1, Tag: "remark-route", Remark: "old", Protocol: "vless", Port: 443, Settings: `{"clients":[{"email":"protected@example.com"}]}`}
	if err := database.GetDB().Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	ctrl := &InboundController{inboundService: service.InboundService{}}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		session.SetAPIAuthUser(c, &model.User{Id: 1})
		c.Next()
	})
	engine.POST("/panel/api/inbounds/:id/guardedRemark", ctrl.reconcileInboundRemark)

	path := "/panel/api/inbounds/" + strconv.Itoa(inbound.Id) + "/guardedRemark"
	post := func(emails []string, header bool) (int, map[string]any) {
		form := url.Values{"tag": {inbound.Tag}, "remark": {"changed"}}
		for _, email := range emails {
			form.Add("deleteFenceEmail", email)
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if header {
			req.Header.Set(wirecodec.MasterPushHeader, "1")
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}

	if code, _ := post([]string{"protected@example.com"}, false); code != http.StatusForbidden {
		t.Fatalf("missing master push header: status = %d, want 403", code)
	}
	code, body := post([]string{"protected@example.com"}, true)
	if code != http.StatusOK {
		t.Fatalf("blocked remark status = %d, want 200", code)
	}
	obj, _ := body["obj"].(map[string]any)
	if body["success"] != false || obj["deleteFenceBlocked"] != true {
		t.Fatalf("blocked remark body = %#v", body)
	}
	code, body = post([]string{"unrelated@example.com"}, true)
	if code != http.StatusOK || body["success"] != true {
		t.Fatalf("allowed remark: status=%d body=%#v", code, body)
	}
}
