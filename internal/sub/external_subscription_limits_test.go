package sub

import (
	"net/http"
	"testing"
)

func TestSubscriptionHTTPClientsBoundResponseHeaders(t *testing.T) {
	base, ok := subscriptionHTTPClient.Transport.(*ssrfAwareProxyTransport)
	if !ok {
		t.Fatalf("transport = %T, want *ssrfAwareProxyTransport", subscriptionHTTPClient.Transport)
	}
	clients := []struct {
		name   string
		client *http.Transport
	}{
		{"direct", base.direct},
		{"proxied", base.proxied},
	}
	for _, tc := range clients {
		t.Run(tc.name, func(t *testing.T) {
			if tc.client.MaxResponseHeaderBytes != 64<<10 {
				t.Fatalf("MaxResponseHeaderBytes = %d, want %d", tc.client.MaxResponseHeaderBytes, 64<<10)
			}
		})
	}
}
