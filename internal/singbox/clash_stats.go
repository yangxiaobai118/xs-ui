package singbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type clashConnState struct {
	up   int64
	down int64
	user string
}

type clashTracker struct {
	mu    sync.Mutex
	conns map[string]clashConnState
}

func newClashTracker() *clashTracker {
	return &clashTracker{conns: make(map[string]clashConnState)}
}

type clashConnection struct {
	ID       string        `json:"id"`
	Upload   int64         `json:"upload"`
	Download int64         `json:"download"`
	Metadata clashMetadata `json:"metadata"`
}

type clashConnections struct {
	Connections []clashConnection `json:"connections"`
}

// Sample accumulates per-user deltas from the Clash connection list.
func (t *clashTracker) Sample(ctx context.Context, addr string) (map[string][2]int64, error) {
	out, _, err := t.SampleWithOnline(ctx, addr)
	return out, err
}

// SampleWithOnline also reports every user with a live connection.
func (t *clashTracker) SampleWithOnline(ctx context.Context, addr string) (map[string][2]int64, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/connections", nil)
	if err != nil {
		return nil, nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("clash api returned %d", resp.StatusCode)
	}
	var payload clashConnections
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, nil, err
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	seen := make(map[string]bool, len(payload.Connections))
	online := make(map[string]struct{}, len(payload.Connections))
	out := make(map[string][2]int64)
	for _, conn := range payload.Connections {
		seen[conn.ID] = true
		prev, ok := t.conns[conn.ID]
		user := strings.TrimSpace(conn.Metadata.User)
		if user == "" {
			user = prev.user
		}
		if user == "" {
			if tag := conn.Metadata.inboundTag(); tag != "" {
				user = "inbound:" + tag
			}
		}
		if user != "" {
			online[user] = struct{}{}
		}
		if !ok {
			// First sighting counts bytes already transferred.
			prev = clashConnState{}
		}
		up := conn.Upload - prev.up
		down := conn.Download - prev.down
		if up < 0 {
			up = conn.Upload
		}
		if down < 0 {
			down = conn.Download
		}
		t.conns[conn.ID] = clashConnState{up: conn.Upload, down: conn.Download, user: user}
		if user == "" || (up == 0 && down == 0) {
			continue
		}
		cur := out[user]
		cur[0] += up
		cur[1] += down
		out[user] = cur
	}
	for id := range t.conns {
		if !seen[id] {
			delete(t.conns, id)
		}
	}
	users := make([]string, 0, len(online))
	for user := range online {
		users = append(users, user)
	}
	sort.Strings(users)
	return out, users, nil
}
