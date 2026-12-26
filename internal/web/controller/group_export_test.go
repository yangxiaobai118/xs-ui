package controller

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
)

func TestWriteGroupSubscriptionExport(t *testing.T) {
	var out bytes.Buffer
	links := service.PanelSubscriptionLinks{Enable: true, URI: "https://panel/sub/", JSONEnable: true, JSONURI: "https://panel/json/"}
	err := writeGroupSubscriptionExport(&out, links, func(visit func(email, subID string) error) error {
		if err := visit("alice@example.com", "sub-a"); err != nil {
			return err
		}
		return visit("bob@example.com", "sub-b")
	})
	if err != nil {
		t.Fatal(err)
	}
	got := out.String()
	want := "alice@example.com\thttps://panel/sub/sub-a\thttps://panel/json/sub-a\nbob@example.com\thttps://panel/sub/sub-b\thttps://panel/json/sub-b"
	if got != want {
		t.Fatalf("export = %q, want %q", got, want)
	}
	if len(strings.Split(got, "\n")) != 2 {
		t.Fatalf("unexpected export line count: %q", got)
	}
}
