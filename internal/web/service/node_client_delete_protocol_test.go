package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

func protocolTestNode(t *testing.T, srv *httptest.Server) *model.Node {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	node := &model.Node{
		Name: "protocol-node", Scheme: "http", Address: u.Hostname(), Port: port, BasePath: "/",
		ApiToken: "tok", Enable: true, AllowPrivateAddress: true, TlsVerifyMode: "skip",
	}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatal(err)
	}
	return node
}

func queueProtocolDelete(t *testing.T, nodeID int, email string) {
	t.Helper()
	db := database.GetDB()
	if err := db.Create(&model.ClientRecord{Email: email, CreatedAt: time.Now().UnixMilli()}).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := queueNodeClientDeletes(db, &nodeID, []string{email})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Identity == "" {
		t.Fatalf("queued rows = %+v", rows)
	}
}

func pendingProtocolDeleteCount(t *testing.T, nodeID int, email string) int64 {
	t.Helper()
	var count int64
	if err := database.GetDB().Model(&model.NodePendingClientDelete{}).
		Where("node_id = ? AND email = ?", nodeID, email).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestDeliverNodeClientDeletesFallsBackForOldNode(t *testing.T) {
	setupBulkDB(t)
	const email = "old-master-node@test"
	var legacyCalls, bindingCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(wirecodec.CapsHeader, wirecodec.CapZstd)
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/panel/api/clients/del/"):
			if r.URL.RawQuery != "" {
				t.Errorf("legacy delete carried query %q", r.URL.RawQuery)
			}
			legacyCalls.Add(1)
			_, _ = w.Write([]byte(`{"success":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/clients/get":
			bindingCalls.Add(1)
			_, _ = w.Write([]byte(`{"success":true,"obj":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/server/status":
			_, _ = w.Write([]byte(`{"success":true,"obj":{}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected", http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	node := protocolTestNode(t, srv)
	queueProtocolDelete(t, node.Id, email)
	remote := runtime.NewRemote(node, nil)
	if err := remote.CheckPreserveClientTraffic(context.Background()); err == nil {
		t.Fatal("old node unexpectedly advertised preserve-client-traffic")
	}
	if remote.SupportsBoundClientDelete() {
		t.Fatal("old node unexpectedly advertised bound-client-delete")
	}
	if err := deliverNodeClientDeletes(context.Background(), node.Id, remote, nodeMoveFences{}); err != nil {
		t.Fatalf("deliver legacy delete: %v", err)
	}
	if legacyCalls.Load() != 1 || bindingCalls.Load() != 0 {
		t.Fatalf("legacy/binding calls = %d/%d, want 1/0", legacyCalls.Load(), bindingCalls.Load())
	}
	if got := pendingProtocolDeleteCount(t, node.Id, email); got != 0 {
		t.Fatalf("pending rows after legacy delivery = %d, want 0", got)
	}
}

func TestDeliverNodeClientDeletesUsesBoundProtocolAndReplayIsIdempotent(t *testing.T) {
	setupBulkDB(t)
	const email = "bound-master-node@test"
	var bindingCalls, deleteCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(wirecodec.CapsHeader, wirecodec.NodeCaps)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/server/status":
			_, _ = w.Write([]byte(`{"success":true,"obj":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/panel/api/clients/get":
			bindingCalls.Add(1)
			if r.URL.Query().Get("email") != email || r.URL.Query().Get("deleteBinding") == "" {
				t.Errorf("binding query = %q", r.URL.RawQuery)
			}
			if r.Header.Get(wirecodec.MasterPushHeader) != "1" {
				t.Error("binding probe missing master push header")
			}
			_, _ = w.Write([]byte(`{"success":true,"obj":{"deleteRecordId":42,"deleteVersion":"bound-version"}}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/panel/api/clients/del/"):
			deleteCalls.Add(1)
			if r.URL.Query().Get("identity") != "bound-version" || r.URL.Query().Get("recordId") != "42" {
				t.Errorf("bound delete query = %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"success":true,"obj":{"deleteOutcome":"applied"}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected", http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	node := protocolTestNode(t, srv)
	queueProtocolDelete(t, node.Id, email)
	remote := runtime.NewRemote(node, nil)
	if err := remote.CheckWireguardDevices(context.Background()); err != nil {
		t.Fatalf("prime node capabilities: %v", err)
	}
	if !remote.SupportsBoundClientDelete() {
		t.Fatal("new node did not advertise bound-client-delete")
	}
	if err := deliverNodeClientDeletes(context.Background(), node.Id, remote, nodeMoveFences{}); err != nil {
		t.Fatalf("deliver bound delete: %v", err)
	}
	if bindingCalls.Load() != 1 || deleteCalls.Load() != 1 {
		t.Fatalf("binding/delete calls = %d/%d, want 1/1", bindingCalls.Load(), deleteCalls.Load())
	}
	if got := pendingProtocolDeleteCount(t, node.Id, email); got != 0 {
		t.Fatalf("pending rows after bound delivery = %d, want 0", got)
	}
	if err := deliverNodeClientDeletes(context.Background(), node.Id, remote, nodeMoveFences{}); err != nil {
		t.Fatalf("replay delivery: %v", err)
	}
	if bindingCalls.Load() != 1 || deleteCalls.Load() != 1 {
		t.Fatalf("replay binding/delete calls = %d/%d, want 1/1", bindingCalls.Load(), deleteCalls.Load())
	}
}

func TestDeliverNodeClientDeletesRetriesAfterRestart(t *testing.T) {
	setupBulkDB(t)
	const email = "restart-delete@test"
	var fail atomic.Bool
	fail.Store(true)
	var deleteCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/panel/api/clients/del/") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected", http.StatusBadGateway)
			return
		}
		deleteCalls.Add(1)
		if fail.Load() {
			_, _ = w.Write([]byte(`{"success":false,"msg":"node offline"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	node := protocolTestNode(t, srv)
	queueProtocolDelete(t, node.Id, email)
	if err := deliverNodeClientDeletes(context.Background(), node.Id, runtime.NewRemote(node, nil), nodeMoveFences{}); err == nil {
		t.Fatal("delete delivery succeeded while the node rejected it")
	}
	if got := pendingProtocolDeleteCount(t, node.Id, email); got != 1 {
		t.Fatalf("pending rows after rejection = %d, want 1", got)
	}
	fail.Store(false)
	if err := deliverNodeClientDeletes(context.Background(), node.Id, runtime.NewRemote(node, nil), nodeMoveFences{}); err != nil {
		t.Fatalf("retry after restart: %v", err)
	}
	if deleteCalls.Load() != 2 {
		t.Fatalf("delete calls = %d, want 2", deleteCalls.Load())
	}
	if got := pendingProtocolDeleteCount(t, node.Id, email); got != 0 {
		t.Fatalf("pending rows after restart retry = %d, want 0", got)
	}
}
