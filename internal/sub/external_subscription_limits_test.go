package sub

import (
	"net/http"
	"testing"
)

func TestSubscriptionHTTPClientsBoundResponseHeaders(t *testing.T) {
	clients := []struct {
		name   string
		client *http.Client
	}{
		{"direct", subscriptionHTTPClient},
		{"proxied", proxiedSubscriptionHTTPClient},
	}
	for _, tc := range clients {
		t.Run(tc.name, func(t *testing.T) {
			tr, ok := tc.client.Transport.(*http.Transport)
			if !ok {
				t.Fatalf("transport = %T, want *http.Transport", tc.client.Transport)
			}
			if tr.MaxResponseHeaderBytes != 64<<10 {
				t.Fatalf("MaxResponseHeaderBytes = %d, want %d", tr.MaxResponseHeaderBytes, 64<<10)
			}
		})
	}
}
