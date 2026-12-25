package sub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/subleak"
)

func leakRequest(t *testing.T, router *gin.Engine, method, path, accept, clientIP string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://sub.example.com"+path, nil)
	req.RemoteAddr = "127.0.0.1:45678"
	req.Header.Set("X-Forwarded-For", clientIP)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func leakOptions(detector *subleak.Detector) []SUBControllerOption {
	return []SUBControllerOption{
		WithSUBEncryption(false),
		WithSUBLeakObserver(detector.Observe, "127.0.0.1/32"),
	}
}

func everyReport(subleak.Report) bool { return true }

func TestSubLeakRouteObservationGate(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		path       func(string) string
		accept     string
		wantCode   int
		wantEvents int
	}{
		{"raw", http.MethodGet, func(id string) string { return "/sub/" + id }, "", http.StatusOK, 1},
		{"HTML page", http.MethodGet, func(id string) string { return "/sub/" + id }, "text/html", http.StatusOK, 1},
		{"info JSON", http.MethodGet, func(id string) string { return "/sub/" + id + "?format=info" }, "", http.StatusOK, 0},
		{"status", http.MethodGet, func(id string) string { return "/sub/" + id + "/hwid-status" }, "", http.StatusOK, 0},
		{"HEAD", http.MethodHead, func(id string) string { return "/sub/" + id }, "", http.StatusOK, 0},
		{"wrong id", http.MethodGet, func(string) string { return "/sub/does-not-exist" }, "", http.StatusNotFound, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			detector := subleak.New(2, 24*time.Hour)
			router, subID := initHwidSubRouter(t, 0, leakOptions(detector)...)
			for i := 0; i < 3; i++ {
				rec := leakRequest(t, router, tc.method, tc.path(subID), tc.accept, fmt.Sprintf("203.0.113.%d", 10+i))
				if rec.Code != tc.wantCode {
					t.Fatalf("%s %s status = %d, want %d; body=%s", tc.method, tc.path(subID), rec.Code, tc.wantCode, rec.Body.String())
				}
			}
			if reports := len(detector.Drain(everyReport)); reports != tc.wantEvents {
				t.Fatalf("leak events = %d, want %d", reports, tc.wantEvents)
			}
		})
	}
}

// The report names the subscription's clients but never exposes its bearer id.
func TestSubLeakReportCarriesClientsNotSubscriptionID(t *testing.T) {
	detector := subleak.New(2, 24*time.Hour)
	router, subID := initHwidSubRouter(t, 0, leakOptions(detector)...)
	for i := 0; i < 3; i++ {
		rec := leakRequest(t, router, http.MethodGet, "/sub/"+subID, "", fmt.Sprintf("203.0.113.%d", 10+i))
		if rec.Code != http.StatusOK {
			t.Fatalf("fetch %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	reports := detector.Drain(everyReport)
	if len(reports) != 1 {
		t.Fatalf("reports = %d, want 1", len(reports))
	}
	if len(reports[0].Labels.Emails) == 0 {
		t.Fatalf("report labels = %+v, want the subscription's client", reports[0].Labels)
	}
	if reports[0].Label == subID {
		t.Fatalf("report label exposes the subscription id: %q", reports[0].Label)
	}
}
