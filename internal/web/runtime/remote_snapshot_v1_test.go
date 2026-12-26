package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchTrafficSnapshotUsesV1Endpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/panel/api/inbounds/trafficSnapshot" {
			t.Fatalf("unexpected path: %s", req.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"obj":{"version":1,"structure":{"inbounds":[{"id":1,"tag":"snap","settings":"{}","streamSettings":"{}"}],"attachments":[]},"inboundTraffic":[{"id":1,"up":5,"down":7}],"clients":[{"id":9,"inboundId":1,"email":"a@example.com","enable":true,"up":3,"down":4}],"onlineTree":{"g":["a@example.com"]}}}`))
	}))
	defer srv.Close()
	r := NewRemote(nodeForPlainServer(t, srv, "verify", "tok"), nil)
	snap, err := r.FetchTrafficSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Inbounds) != 1 || snap.Inbounds[0].Up != 5 || snap.Inbounds[0].Down != 7 {
		t.Fatalf("inbounds = %+v", snap.Inbounds)
	}
	if len(snap.Inbounds[0].ClientStats) != 1 || snap.Inbounds[0].ClientStats[0].Email != "a@example.com" || snap.Inbounds[0].ClientStats[0].Up != 3 {
		t.Fatalf("client stats = %+v", snap.Inbounds[0].ClientStats)
	}
	if len(snap.OnlineTree["g"]) != 1 {
		t.Fatalf("online tree = %+v", snap.OnlineTree)
	}
}
