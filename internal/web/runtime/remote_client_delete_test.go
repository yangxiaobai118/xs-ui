package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func TestRemoteBoundClientDeleteProtocol(t *testing.T) {
	var deletedPath, deletedIdentity, deletedRecord string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(wirecodec.CapsHeader, wirecodec.NodeCaps)
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/panel/api/clients/get":
			if req.URL.Query().Get("deleteBinding") == "" || req.Header.Get(wirecodec.MasterPushHeader) != "1" {
				t.Fatalf("binding probe query/header = %q/%q", req.URL.RawQuery, req.Header.Get(wirecodec.MasterPushHeader))
			}
			_, _ = w.Write([]byte(`{"success":true,"obj":{"deleteRecordId":7,"deleteVersion":"bound-version"}}`))
		case req.Method == http.MethodPost && req.URL.Path == "/panel/api/clients/del/bound@test":
			deletedPath = req.URL.Path
			deletedIdentity = req.URL.Query().Get("identity")
			deletedRecord = req.URL.Query().Get("recordId")
			_, _ = w.Write([]byte(`{"success":true,"obj":{"deleteOutcome":"applied"}}`))
		default:
			t.Fatalf("unexpected request %s %s", req.Method, req.URL.String())
		}
	}))
	defer srv.Close()
	r := NewRemote(nodeForPlainServer(t, srv, "skip", "tok"), nil)
	recordID, version, supported, err := r.BindClientDelete(context.Background(), "bound@test", "original-identity")
	if err != nil {
		t.Fatal(err)
	}
	if !supported || recordID != 7 || version != "bound-version" {
		t.Fatalf("binding = (%d, %q, %t)", recordID, version, supported)
	}
	if !r.SupportsBoundClientDelete() {
		t.Fatal("bound delete capability not learned from the response")
	}
	if err := r.DeleteBoundClient(context.Background(), "bound@test", version, recordID); err != nil {
		t.Fatal(err)
	}
	if deletedPath != "/panel/api/clients/del/bound@test" || deletedIdentity != "bound-version" || deletedRecord != "7" {
		t.Fatalf("delete request = path=%q identity=%q record=%q", deletedPath, deletedIdentity, deletedRecord)
	}
}
