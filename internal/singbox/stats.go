package singbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Traffic is one aggregated counter row: an inbound tag and its live bytes.
type Traffic struct {
	Name string `json:"name"`
	Up   int64  `json:"up"`
	Down int64  `json:"down"`
}

// ClashTraffic sums the active connections the clash_api reports per inbound
// tag; official sing-box builds ship clash_api but not the v2ray stats API.
func ClashTraffic(ctx context.Context, addr string) ([]Traffic, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, fmt.Errorf("clash api address is empty")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/connections", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query clash api: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("query clash api: HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Connections []struct {
			Metadata struct {
				Inbound string `json:"inbound"`
			} `json:"metadata"`
			Upload   int64 `json:"upload"`
			Download int64 `json:"download"`
		} `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode clash api: %w", err)
	}
	byName := map[string]*Traffic{}
	for _, conn := range payload.Connections {
		tag := strings.TrimSpace(conn.Metadata.Inbound)
		if tag == "" {
			tag = "unknown"
		}
		entry, ok := byName[tag]
		if !ok {
			entry = &Traffic{Name: tag}
			byName[tag] = entry
		}
		entry.Up += conn.Upload
		entry.Down += conn.Download
	}
	out := make([]Traffic, 0, len(byName))
	for _, entry := range byName {
		out = append(out, *entry)
	}
	return out, nil
}
