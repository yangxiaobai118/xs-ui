package singbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClashTrafficSumsActiveConnectionsPerInbound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			t.Errorf("path = %q, want /connections", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"connections":[
			{"metadata":{"inbound":"anytls-443"},"upload":10,"download":20},
			{"metadata":{"inbound":"anytls-443"},"upload":1,"download":2},
			{"metadata":{},"upload":3,"download":4}
		]}`))
	}))
	defer server.Close()

	addr := strings.TrimPrefix(server.URL, "http://")
	rows, err := ClashTraffic(context.Background(), addr)
	if err != nil {
		t.Fatalf("ClashTraffic: %v", err)
	}
	byName := map[string]Traffic{}
	for _, row := range rows {
		byName[row.Name] = row
	}
	if got := byName["anytls-443"]; got.Up != 11 || got.Down != 22 {
		t.Fatalf("anytls row = %#v", got)
	}
	if got := byName["unknown"]; got.Up != 3 || got.Down != 4 {
		t.Fatalf("unknown row = %#v", got)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %#v, want exactly two inbound tags", rows)
	}
}

func TestClashTrafficRejectsNon200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	if _, err := ClashTraffic(context.Background(), strings.TrimPrefix(server.URL, "http://")); err == nil {
		t.Fatal("a non-200 clash api must be reported")
	}
}

func TestClashTrafficReadsSingboxInboundType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"connections":[
			{"metadata":{"type":"anytls/anytls-443"},"upload":10,"download":20}
		]}`))
	}))
	defer server.Close()

	rows, err := ClashTraffic(context.Background(), strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatalf("ClashTraffic: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != "anytls-443" || rows[0].Up != 10 || rows[0].Down != 20 {
		t.Fatalf("rows = %+v, want anytls-443 10/20", rows)
	}
}
