package singbox

import (
	"context"
	"time"
)

var clashStats = newClashTracker()

// CollectClashTraffic samples the Clash connection list for per-user deltas.
func CollectClashTraffic() map[string][2]int64 {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := clashStats.Sample(ctx, "127.0.0.1:9090")
	if err != nil {
		return nil
	}
	return out
}
