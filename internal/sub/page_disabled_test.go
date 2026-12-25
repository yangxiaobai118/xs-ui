package sub

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSubPageDisabledRejectsHTMLAndInfoRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := newTestSUBController()
	ctrl.pageDisabled = true
	for _, target := range []string{"/sub/test?format=info", "/sub/test"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		if target == "/sub/test" {
			c.Request.Header.Set("Accept", "text/html")
			if !ctrl.maybeServeSubPage(c, subPageFormatRaw) {
				t.Fatal("page request was not handled")
			}
		} else if !ctrl.maybeServeSubInfo(c) {
			t.Fatal("info request was not handled")
		}
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", target, w.Code)
		}
	}
}
