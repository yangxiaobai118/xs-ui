package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func TestRemoteNamesTheFallbacksANodeRefuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":false,"msg":"receiver rejected VLESS fallback settings","code":"INBOUND_FALLBACK_INVALID","obj":["127.0.0.1:8080","/run/none.sock"]}`))
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "edge", "tok"), nil)
	err := r.AddInbound(context.Background(), &model.Inbound{Tag: "edge"})
	if !errors.Is(err, wirecodec.InboundFallbackInvalid) {
		t.Fatalf("err = %v, want InboundFallbackInvalid", err)
	}
	var refused wirecodec.RefusedFallbacks
	if !errors.As(err, &refused) {
		t.Fatalf("err = %v, want it to name the refused dests", err)
	}
	if !reflect.DeepEqual([]string(refused), []string{"127.0.0.1:8080", "/run/none.sock"}) {
		t.Fatalf("refused = %v", refused)
	}
}
