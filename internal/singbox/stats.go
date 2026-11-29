package singbox

import (
	"context"
	"fmt"
	"strings"

	statsService "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Traffic is one aggregated counter from the v2ray stats API the sing-box
// v2ray_api service exposes: inbound>>><tag> or user>>><name>.
type Traffic struct {
	Name string `json:"name"`
	Up   int64  `json:"up"`
	Down int64  `json:"down"`
}

// QueryStats reads every counter once; callers map names onto inbound tags.
func QueryStats(ctx context.Context, addr string) ([]Traffic, error) {
	if strings.TrimSpace(addr) == "" {
		return nil, fmt.Errorf("stats address is empty")
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("connect sing-box stats: %w", err)
	}
	defer conn.Close()
	client := statsService.NewStatsServiceClient(conn)
	resp, err := client.QueryStats(ctx, &statsService.QueryStatsRequest{Pattern: "", Reset_: false})
	if err != nil {
		return nil, fmt.Errorf("query sing-box stats: %w", err)
	}
	byName := map[string]*Traffic{}
	for _, stat := range resp.GetStat() {
		scope, name, direction, ok := parseStatName(stat.GetName())
		if !ok {
			continue
		}
		key := scope + ":" + name
		entry, exists := byName[key]
		if !exists {
			entry = &Traffic{Name: name}
			byName[key] = entry
		}
		if direction == "uplink" {
			entry.Up += stat.GetValue()
		} else {
			entry.Down += stat.GetValue()
		}
	}
	out := make([]Traffic, 0, len(byName))
	for _, entry := range byName {
		out = append(out, *entry)
	}
	return out, nil
}

// parseStatName splits inbound>>>tag>>>traffic>>>uplink style counter names.
func parseStatName(name string) (scope, target, direction string, ok bool) {
	parts := strings.Split(name, ">>>")
	if len(parts) != 4 || parts[2] != "traffic" {
		return "", "", "", false
	}
	switch parts[0] {
	case "inbound", "user":
		return parts[0], parts[1], parts[3], true
	}
	return "", "", "", false
}
