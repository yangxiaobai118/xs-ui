package controller

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/dbtest"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/locale"
)

func TestLegacyMasterDeleteIsAcceptedByNewReceiver(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "xs-ui.db"))
	record := &model.ClientRecord{Email: "legacy-master@test", CreatedAt: time.Now().UnixMilli()}
	if err := database.GetDB().Create(record).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	NewClientController(router.Group("/panel/api/clients"))
	req := httptest.NewRequest(http.MethodPost, "/panel/api/clients/del/"+record.Email, nil)
	req.Header.Set(wirecodec.MasterPushHeader, "1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var response struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Success {
		t.Fatalf("legacy delete response = %s", w.Body.String())
	}
	var remaining model.ClientRecord
	if err := database.GetDB().Where("email = ?", record.Email).First(&remaining).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("record after legacy delete = %v, want not found", err)
	}
}
