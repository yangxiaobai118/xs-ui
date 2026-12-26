package service

import (
	"encoding/json"
	"strings"
)

func isNonListeningHandler(protocol string) bool {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "tun", "freedom", "blackhole", "dns", "loopback":
		return true
	default:
		return false
	}
}

func isNonListeningStream(streamSettings string) bool {
	if !strings.Contains(strings.ToLower(streamSettings), "xdrive") {
		return false
	}
	var ss struct {
		Network string  `json:"network"`
		Method  *string `json:"method"`
	}
	if json.Unmarshal([]byte(streamSettings), &ss) != nil {
		return false
	}
	network := ss.Network
	if ss.Method != nil {
		network = *ss.Method
	}
	return strings.EqualFold(strings.TrimSpace(network), "xdrive")
}
