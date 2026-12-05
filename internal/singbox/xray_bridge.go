package singbox

import (
	"encoding/json"
	"strconv"
	"strings"
)

type xrayOutbound struct {
	Tag      string         `json:"tag"`
	Protocol string         `json:"protocol"`
	Settings map[string]any `json:"settings"`
}

type xrayRule struct {
	OutboundTag string   `json:"outboundTag"`
	InboundTag  []string `json:"inboundTag"`
	Domain      []string `json:"domain"`
	IP          []string `json:"ip"`
	Port        string   `json:"port"`
	Network     string   `json:"network"`
	Protocol    []string `json:"protocol"`
}

type xrayRouting struct {
	Routing struct {
		Rules []xrayRule `json:"rules"`
	} `json:"routing"`
	Outbounds []xrayOutbound `json:"outbounds"`
}

// MirrorXrayRoute maps the security-relevant Xray outbounds and routing rules
// into sing-box equivalents. Unsupported entries are dropped.
func MirrorXrayRoute(raw string) ([]any, []any) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var cfg xrayRouting
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, nil
	}
	outbounds := make([]any, 0, len(cfg.Outbounds))
	mapped := map[string]bool{"direct": true}
	for _, outbound := range cfg.Outbounds {
		tag := strings.TrimSpace(outbound.Tag)
		if tag == "" || mapped[tag] {
			continue
		}
		var item map[string]any
		switch outbound.Protocol {
		case "freedom":
			item = map[string]any{"type": "direct", "tag": tag}
		case "blackhole":
			item = map[string]any{"type": "block", "tag": tag}
		case "socks", "http":
			server, port := firstServer(outbound.Settings)
			if server == "" || port == 0 {
				continue
			}
			item = map[string]any{
				"type": outbound.Protocol, "tag": tag,
				"server": server, "server_port": port,
			}
		default:
			continue
		}
		mapped[tag] = true
		outbounds = append(outbounds, item)
	}
	rules := make([]any, 0, len(cfg.Routing.Rules))
	for _, rule := range cfg.Routing.Rules {
		if rule.OutboundTag == "" || !mapped[rule.OutboundTag] {
			continue
		}
		if item, ok := convertXrayRule(rule); ok {
			rules = append(rules, item)
		}
	}
	return outbounds, rules
}

func firstServer(settings map[string]any) (string, int) {
	servers, _ := settings["servers"].([]any)
	if len(servers) == 0 {
		return "", 0
	}
	first, _ := servers[0].(map[string]any)
	address, _ := first["address"].(string)
	port, _ := first["port"].(float64)
	return strings.TrimSpace(address), int(port)
}

func convertXrayRule(rule xrayRule) (map[string]any, bool) {
	item := map[string]any{"outbound": rule.OutboundTag}
	if len(rule.InboundTag) > 0 {
		item["inbound"] = rule.InboundTag
	}
	if len(rule.Protocol) > 0 {
		item["protocol"] = rule.Protocol
	}
	if rule.Network != "" {
		if strings.Contains(rule.Network, ",") {
			item["network"] = strings.Split(rule.Network, ",")
		} else {
			item["network"] = rule.Network
		}
	}
	if rule.Port != "" {
		ports, ranges := splitPorts(rule.Port)
		if len(ports) > 0 {
			item["port"] = ports
		}
		if len(ranges) > 0 {
			item["port_range"] = ranges
		}
	}
	geosite, domains, suffixes, regex, keywords := splitDomains(rule.Domain)
	if len(geosite) > 0 {
		item["geosite"] = geosite
	}
	if len(domains) > 0 {
		item["domain"] = domains
	}
	if len(suffixes) > 0 {
		item["domain_suffix"] = suffixes
	}
	if len(regex) > 0 {
		item["domain_regex"] = regex
	}
	if len(keywords) > 0 {
		item["domain_keyword"] = keywords
	}
	ipCIDRs, geoip, private := splitIPs(rule.IP)
	if len(ipCIDRs) > 0 {
		item["ip_cidr"] = ipCIDRs
	}
	if len(geoip) > 0 {
		item["geoip"] = geoip
	}
	if private {
		item["ip_is_private"] = true
	}
	return item, len(item) > 1
}

func splitPorts(raw string) ([]int, []string) {
	var ports []int
	var ranges []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			ranges = append(ranges, strings.ReplaceAll(part, "-", ":"))
			continue
		}
		if value, err := strconv.Atoi(part); err == nil {
			ports = append(ports, value)
		}
	}
	return ports, ranges
}

func splitDomains(values []string) (geosite, domains, suffixes, regex, keywords []string) {
	for _, value := range values {
		switch {
		case strings.HasPrefix(value, "geosite:"):
			geosite = append(geosite, strings.TrimPrefix(value, "geosite:"))
		case strings.HasPrefix(value, "full:"):
			domains = append(domains, strings.TrimPrefix(value, "full:"))
		case strings.HasPrefix(value, "domain:"):
			suffixes = append(suffixes, strings.TrimPrefix(value, "domain:"))
		case strings.HasPrefix(value, "regexp:"):
			regex = append(regex, strings.TrimPrefix(value, "regexp:"))
		case strings.HasPrefix(value, "keyword:"):
			keywords = append(keywords, strings.TrimPrefix(value, "keyword:"))
		default:
			suffixes = append(suffixes, value)
		}
	}
	return
}

func splitIPs(values []string) (cidrs, geoip []string, private bool) {
	for _, value := range values {
		switch {
		case value == "geoip:private":
			private = true
		case strings.HasPrefix(value, "geoip:"):
			geoip = append(geoip, strings.TrimPrefix(value, "geoip:"))
		default:
			cidrs = append(cidrs, value)
		}
	}
	return
}
