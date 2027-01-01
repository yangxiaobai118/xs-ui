package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func TestWriteInboundConfigFailureNamesRefusedFallbacks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	err := fmt.Errorf("fallback refused: %w", wirecodec.RefusedFallbacks{"127.0.0.1:8080", "/run/none.sock"})
	writeInboundConfigFailure(c, true, err)

	var env struct {
		Success bool     `json:"success"`
		Code    string   `json:"code"`
		Obj     []string `json:"obj"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v: %s", err, w.Body.String())
	}
	if env.Success || env.Code != string(wirecodec.InboundFallbackInvalid) {
		t.Fatalf("envelope = %s", w.Body.String())
	}
	if !reflect.DeepEqual(env.Obj, []string{"127.0.0.1:8080", "/run/none.sock"}) {
		t.Fatalf("refused = %v", env.Obj)
	}
}

func TestWriteInboundConfigFailureCarriesTheReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writeInboundConfigFailure(c, true, wirecodec.WithInboundConfigRejection(fmt.Errorf("port busy"), wirecodec.InboundPortConflict))

	var env struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v: %s", err, w.Body.String())
	}
	if env.Success || env.Code != string(wirecodec.InboundPortConflict) {
		t.Fatalf("envelope = %s", w.Body.String())
	}
}

func TestWriteInboundConfigFailureKeepsLocalDetail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/panel/api/inbounds/add", nil)
	writeInboundConfigFailure(c, false, fmt.Errorf("pushed fallback to 127.0.0.1:9 is invalid"))

	var env struct {
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v: %s", err, w.Body.String())
	}
	if env.Success || !strings.Contains(env.Msg, "fallback") || env.Code != "" {
		t.Fatalf("local admin response = %s, want the detailed message without a node reason code", w.Body.String())
	}
}
