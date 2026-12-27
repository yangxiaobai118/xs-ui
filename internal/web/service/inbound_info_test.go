package service

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func TestInboundInfoPagesTunnelPeersInStoredOrder(t *testing.T) {
	db := initNodeSnapshotDB(t, filepath.Join(testTempDir(t), "info.db"))
	clients := make([]map[string]any, 0, 51)
	for i := 0; i < 51; i++ {
		clients = append(clients, map[string]any{"email": fmt.Sprintf("peer-%02d@example.test", i), "privateKey": fmt.Sprintf("private-%02d", i)})
	}
	settings, err := json.Marshal(map[string]any{"secretKey": "server-key", "clients": clients})
	if err != nil {
		t.Fatal(err)
	}
	inbound := model.Inbound{UserId: 1, Tag: "info-tunnel", Port: 24443, Protocol: model.WireGuard, Settings: string(settings)}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	svc := new(InboundService)
	ctx := context.Background()
	first, err := svc.GetInboundInfo(ctx, 1, inbound.Id, 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.TotalPeers != 51 || first.PeerOffset != 0 || !strings.Contains(first.Inbound.Settings, "peer-00@example.test") || strings.Contains(first.Inbound.Settings, "peer-50@example.test") {
		t.Fatalf("first page = %+v", first)
	}
	second, err := svc.GetInboundInfo(ctx, 1, inbound.Id, 2)
	if err != nil {
		t.Fatal(err)
	}
	if second.TotalPeers != 51 || second.PeerOffset != 50 || !strings.Contains(second.Inbound.Settings, "peer-50@example.test") {
		t.Fatalf("second page = %+v", second)
	}
	offsets := []int{}
	total := 0
	err = svc.WalkInboundPeerPages(ctx, 1, inbound.Id, func(page *InboundInfoPage) error {
		offsets = append(offsets, page.PeerOffset)
		var parsed struct {
			Clients []struct{ Email string } `json:"clients"`
		}
		if err := json.Unmarshal([]byte(page.Inbound.Settings), &parsed); err != nil {
			return err
		}
		total += len(parsed.Clients)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offsets) != 2 || offsets[0] != 0 || offsets[1] != 50 || total != 51 {
		t.Fatalf("export pages offsets=%v peers=%d", offsets, total)
	}
}
