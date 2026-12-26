package singbox

import (
	"context"
	"time"
)

var clashStats = newClashTracker()

// CollectClashTraffic samples the Clash connection list for per-user deltas.
func CollectClashTraffic(addr string) map[string][2]int64 {
	out, _ := CollectClashTrafficAndOnline(addr)
	return out
}

// CollectClashTrafficAndOnline returns the deltas and the currently online users.
func CollectClashTrafficAndOnline(addr string) (map[string][2]int64, []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, online, err := clashStats.SampleWithOnline(ctx, addr)
	if err != nil {
		return nil, nil
	}
	return out, online
}
