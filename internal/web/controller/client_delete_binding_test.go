package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/locale"
)

func TestClientGetDeleteBindingHTTP(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	record := &model.ClientRecord{Email: "bound-http@test", SubID: "bound-http-sub", CreatedAt: time.Now().UnixMilli()}
	if err := database.GetDB().Create(record).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	NewClientController(router.Group("/panel/api/clients"))
	query := url.Values{"email": {record.Email}, "deleteBinding": {record.ClientDeleteIdentity()}}
	req := httptest.NewRequest(http.MethodGet, "/panel/api/clients/get?"+query.Encode(), nil)
	req.Header.Set(wirecodec.MasterPushHeader, "1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var response struct {
		Success bool `json:"success"`
		Obj     struct {
			DeleteRecordID int    `json:"deleteRecordId"`
			DeleteVersion  string `json:"deleteVersion"`
			State          string `json:"deleteBindingState"`
		} `json:"obj"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Success || response.Obj.DeleteRecordID != record.Id || response.Obj.DeleteVersion != record.ClientDeleteVersion() {
		t.Fatalf("binding response = %+v", response)
	}
	query.Set("deleteBinding", "wrong-identity")
	req = httptest.NewRequest(http.MethodGet, "/panel/api/clients/get?"+query.Encode(), nil)
	req.Header.Set(wirecodec.MasterPushHeader, "1")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Success || response.Obj.State != "receiver_identity_mismatch" {
		t.Fatalf("mismatch response = %+v", response)
	}
}
