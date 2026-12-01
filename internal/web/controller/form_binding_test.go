package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/middleware"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
)

func bindForm[T any](t *testing.T, values url.Values) (*T, bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	context.Request = request
	return middleware.BindAndValidate[T](context)
}

func TestNginxFrontAcceptsFormBody(t *testing.T) {
	values := url.Values{
		"enable":          {"true"},
		"mode":            {"http"},
		"panelDomain":     {"panel.example.com"},
		"httpPort":        {"80"},
		"httpsPort":       {"443"},
		"internalTlsPort": {"8443"},
		"hsts":            {"true"},
		"http2":           {"true"},
		"gzip":            {"true"},
		"ocsp":            {"false"},
		"extraSites":      {"server { listen 8444; }"},
	}
	front, ok := bindForm[model.NginxFront](t, values)
	if !ok {
		t.Fatal("form-encoded front was rejected")
	}
	if front.Mode != "http" || front.PanelDomain != "panel.example.com" {
		t.Fatalf("front = %+v", front)
	}
	if !front.Enable || !front.HSTS || !front.HTTP2 || !front.Gzip || front.OCSP {
		t.Fatalf("boolean fields = %+v", front)
	}
	if front.ExtraSites != "server { listen 8444; }" {
		t.Fatalf("extraSites = %q", front.ExtraSites)
	}
}

func TestSingboxTLSAcceptsFormBody(t *testing.T) {
	values := url.Values{
		"id":     {"7"},
		"name":   {"us-reality"},
		"server": {`{"server_name":"www.microsoft.com"}`},
		"client": {`{"fingerprint":"chrome"}`},
	}
	tls, ok := bindForm[model.SingboxTLS](t, values)
	if !ok {
		t.Fatal("form-encoded TLS template was rejected")
	}
	if tls.Id != 7 || tls.Name != "us-reality" || tls.Server == "" || tls.Client == "" {
		t.Fatalf("tls = %+v", tls)
	}
}

func TestCertIssueAcceptsFormBody(t *testing.T) {
	values := url.Values{
		"domain":  {"example.com"},
		"email":   {"admin@example.com"},
		"webroot": {"/var/www/html"},
		"staging": {"true"},
	}
	req, ok := bindForm[service.CertIssueRequest](t, values)
	if !ok {
		t.Fatal("form-encoded certificate request was rejected")
	}
	if req.Domain != "example.com" || req.Email != "admin@example.com" || !req.Staging {
		t.Fatalf("request = %+v", req)
	}
}
