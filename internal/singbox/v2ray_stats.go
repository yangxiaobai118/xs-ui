package singbox

import (
	"context"
	"strings"
	"sync"
	"time"

	statspb "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// v2rayStats reads per-user counters from sing-box's v2ray_api, which speaks
// the same StatsService protocol as Xray.
type v2rayStats struct {
	mu        sync.Mutex
	addr      string
	conn      *grpc.ClientConn
	client    statspb.StatsServiceClient
	last      map[string]int64
	baselined bool
}

func newV2rayStats(addr string) *v2rayStats {
	return &v2rayStats{addr: addr, last: make(map[string]int64)}
}

func (s *v2rayStats) ensure() error {
	if s.client != nil {
		return nil
	}
	conn, err := grpc.NewClient(s.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	s.conn = conn
	s.client = statspb.NewStatsServiceClient(conn)
	return nil
}

// CollectUsers returns per-user delta bytes as [up, down] since the last call.
func (s *v2rayStats) CollectUsers() (map[string][2]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensure(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := s.client.QueryStats(ctx, &statspb.QueryStatsRequest{Pattern: "user>>>", Reset_: false})
	if err != nil {
		return nil, err
	}
	out := make(map[string][2]int64)
	for _, stat := range resp.GetStat() {
		parts := strings.Split(stat.GetName(), ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" {
			continue
		}
		name := stat.GetName()
		last := s.last[name]
		if !s.baselined || stat.GetValue() < last {
			last = 0
		}
		delta := stat.GetValue() - last
		s.last[name] = stat.GetValue()
		user := parts[1]
		cur := out[user]
		if parts[3] == "uplink" {
			cur[0] += delta
		} else {
			cur[1] += delta
		}
		out[user] = cur
	}
	s.baselined = true
	return out, nil
}
