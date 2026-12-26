package singbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClashTrackerReadsSingboxInboundType(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upload, download := 10, 20
		if calls.Add(1) > 1 {
			upload, download = 15, 25
		}
		_, _ = w.Write([]byte(`{"connections":[{
			"id":"conn-1",
			"metadata":{"type":"vless/vless-in"},
			"upload":` + strconv.Itoa(upload) + `,
			"download":` + strconv.Itoa(download) + `
		}]}`))
	}))
	defer server.Close()

	tracker := newClashTracker()
	addr := strings.TrimPrefix(server.URL, "http://")
	first, err := tracker.Sample(context.Background(), addr)
	if err != nil {
		t.Fatalf("first sample: %v", err)
	}
	if got := first["inbound:vless-in"]; got != [2]int64{10, 20} {
		t.Fatalf("first sample = %v, want inbound:vless-in 10/20", first)
	}
	second, err := tracker.Sample(context.Background(), addr)
	if err != nil {
		t.Fatalf("second sample: %v", err)
	}
	if got := second["inbound:vless-in"]; got != [2]int64{5, 5} {
		t.Fatalf("second sample = %v, want inbound:vless-in delta 5/5", second)
	}
}

func TestClashTrackerReportsActiveUsersWithoutTraffic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[{
			"id":"idle-conn",
			"metadata":{"user":"alice@example.com"},
			"upload":0,
			"download":0
		}]}`))
	}))
	defer server.Close()

	sample, online, err := newClashTracker().SampleWithOnline(
		context.Background(),
		strings.TrimPrefix(server.URL, "http://"),
	)
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	if len(sample) != 0 {
		t.Fatalf("idle connection produced traffic deltas: %v", sample)
	}
	if len(online) != 1 || online[0] != "alice@example.com" {
		t.Fatalf("online users = %v, want [alice@example.com]", online)
	}
}
