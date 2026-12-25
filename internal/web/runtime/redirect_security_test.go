package runtime

import (
	"errors"
	"net/http"
	"testing"
)

func TestNoCrossHostRedirectBlocksHTTPSDowngrade(t *testing.T) {
	req := func(raw string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	cases := []struct {
		name string
		via  []*http.Request
		next *http.Request
		want error
	}{
		{"same-host https to https", []*http.Request{req("https://node.example:2053/a")}, req("https://node.example:2053/b"), nil},
		{"same-host https to http", []*http.Request{req("https://node.example:2053/a")}, req("http://node.example:2053/b"), http.ErrUseLastResponse},
		{"multi-hop https to http", []*http.Request{req("http://node.example/a"), req("https://node.example/b")}, req("http://node.example/c"), http.ErrUseLastResponse},
		{"http to https", []*http.Request{req("http://node.example/a")}, req("https://node.example/b"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NoCrossHostRedirect(tc.next, tc.via); !errors.Is(got, tc.want) {
				t.Fatalf("NoCrossHostRedirect = %v, want %v", got, tc.want)
			}
		})
	}
}
