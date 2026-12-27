package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

func TestProbePersistsNodeCapsAndNodeView(t *testing.T) {
	setupBulkDB(t)
	var caps atomic.Value
	caps.Store(wirecodec.NodeCaps)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if raw := caps.Load().(string); raw != "" {
			w.Header().Set(wirecodec.CapsHeader, raw)
		}
		_, _ = w.Write([]byte(`{"success":true,"obj":{}}`))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	node := &model.Node{
		Name: "caps-node", Scheme: "http", Address: u.Hostname(), Port: port, BasePath: "/",
		ApiToken: "tok", Enable: true, AllowPrivateAddress: true, TlsVerifyMode: "skip",
	}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatal(err)
	}

	patch, err := (&NodeService{}).probe(context.Background(), node, "", false)
	if err != nil {
		t.Fatalf("probe new node: %v", err)
	}
	if !patch.CapsObserved || !slices.Contains(patch.NodeCaps, wirecodec.CapBoundClientDelete) {
		t.Fatalf("probe caps = %v, observed=%t", patch.NodeCaps, patch.CapsObserved)
	}
	patch.Status = "online"
	patch.LastHeartbeat = time.Now().Unix()
	if err := (&NodeService{}).UpdateHeartbeat(node.Id, patch); err != nil {
		t.Fatal(err)
	}
	var stored model.Node
	if err := database.GetDB().First(&stored, node.Id).Error; err != nil {
		t.Fatal(err)
	}
	view := toNodeView(&stored)
	if view == nil || !view.SupportsBoundClientDelete || !slices.Contains(view.NodeCaps, wirecodec.CapBoundClientDelete) {
		t.Fatalf("node view after new probe = %+v", view)
	}
	if !patch.ToUI(true).SupportsBoundClientDelete {
		t.Fatal("probe result UI did not report bound-client-delete support")
	}

	caps.Store("")
	patch, err = (&NodeService{}).probe(context.Background(), node, "", false)
	if err != nil {
		t.Fatalf("probe old node: %v", err)
	}
	if !patch.CapsObserved || len(patch.NodeCaps) != 0 {
		t.Fatalf("old node caps = %v, observed=%t", patch.NodeCaps, patch.CapsObserved)
	}
	patch.Status = "online"
	patch.LastHeartbeat = time.Now().Unix()
	if err := (&NodeService{}).UpdateHeartbeat(node.Id, patch); err != nil {
		t.Fatal(err)
	}
	if err := database.GetDB().First(&stored, node.Id).Error; err != nil {
		t.Fatal(err)
	}
	view = toNodeView(&stored)
	if view == nil || view.SupportsBoundClientDelete || len(view.NodeCaps) != 0 {
		t.Fatalf("node view after old probe = %+v", view)
	}
}
