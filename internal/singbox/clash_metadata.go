package singbox

import "strings"

// clashMetadata covers the fields sing-box exposes; Clash itself also sends
// inbound/user, while sing-box encodes the inbound tag as "type/tag".
type clashMetadata struct {
	Inbound string `json:"inbound"`
	Type    string `json:"type"`
	User    string `json:"user"`
}

func (m clashMetadata) inboundTag() string {
	if tag := strings.TrimSpace(m.Inbound); tag != "" {
		return tag
	}
	_, tag, ok := strings.Cut(strings.TrimSpace(m.Type), "/")
	if !ok {
		return ""
	}
	return strings.TrimSpace(tag)
}
