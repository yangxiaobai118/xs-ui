package singbox

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// Options carries the panel-level knobs every generated config shares.
type Options struct {
	LogLevel       string
	LogOutput      string
	ClashPort      int
	TLS            map[int]map[string]any
	V2rayAPIListen string
	CertFile       string
	KeyFile        string
	XrayConfig     string
}

func (o Options) logLevel() string {
	if o.LogLevel == "" {
		return "warn"
	}
	return o.LogLevel
}

// BuildConfig renders the complete sing-box config.json for the enabled
// inbounds; the bytes double as the config fingerprint for restarts.
// anytlsPaddingScheme resolves the padding mode; an empty result keeps the
// core's built-in default scheme.
func anytlsPaddingScheme(ib *model.SingboxInbound) []string {
	switch strings.ToLower(strings.TrimSpace(ib.PaddingMode)) {
	case "custom":
		var lines []string
		if err := json.Unmarshal([]byte(ib.PaddingScheme), &lines); err != nil {
			return nil
		}
		return lines
	case "random":
		lines := []string{"stop=8"}
		used := map[int]bool{}
		for len(lines) < 8 {
			n := rand.Intn(8)
			if used[n] {
				continue
			}
			used[n] = true
			low := 200 + rand.Intn(800)
			lines = append(lines, fmt.Sprintf("%d=%d-%d", n, low, low+200+rand.Intn(300)))
		}
		return lines
	default:
		return nil
	}
}

func BuildConfig(inbounds []*model.SingboxInbound, clients map[int][]model.SingboxClient, opts Options) ([]byte, error) {
	built := make([]any, 0, len(inbounds))
	tags := make([]string, 0, len(inbounds))
	users := make([]string, 0, len(clients))
	for _, ib := range inbounds {
		if ib == nil || !ib.Enable {
			continue
		}
		// Naive refuses to start without users; keep it out until one exists.
		if ib.Protocol == "naive" && len(clients[ib.Id]) == 0 {
			continue
		}
		if err := ValidateInbound(ib); err != nil {
			return nil, fmt.Errorf("inbound %s: %w", ib.Tag, err)
		}
		obj, err := buildInbound(ib, clients[ib.Id], opts)
		if err != nil {
			return nil, fmt.Errorf("inbound %s: %w", ib.Tag, err)
		}
		built = append(built, obj)
		tags = append(tags, ib.Tag)
		for _, client := range clients[ib.Id] {
			if client.Enable && client.Name != "" {
				users = append(users, client.Name)
			}
		}
	}

	logBlock := map[string]any{"level": opts.logLevel(), "timestamp": true}
	if opts.LogOutput != "" {
		logBlock["output"] = opts.LogOutput
	}
	outbounds := []any{map[string]any{"type": "direct", "tag": "direct"}}
	rules := []any{map[string]any{"ip_is_private": true, "outbound": "direct"}}
	if opts.XrayConfig != "" {
		extraOutbounds, extraRules := MirrorXrayRoute(opts.XrayConfig)
		for _, outbound := range extraOutbounds {
			if item, ok := outbound.(map[string]any); ok && item["tag"] == "direct" {
				continue
			}
			outbounds = append(outbounds, outbound)
		}
		rules = append(extraRules, rules...)
	}
	cfg := map[string]any{
		"log":       logBlock,
		"inbounds":  built,
		"outbounds": outbounds,
		"route": map[string]any{
			"rules": rules,
			"final": "direct",
		},
	}
	experimental := map[string]any{}
	if opts.ClashPort > 0 {
		experimental["clash_api"] = map[string]any{
			"external_controller": fmt.Sprintf("127.0.0.1:%d", opts.ClashPort),
			"default_mode":        "direct",
		}
	}
	if opts.V2rayAPIListen != "" {
		stats := map[string]any{"enabled": true}
		if len(tags) > 0 {
			stats["inbounds"] = tags
		}
		if len(users) > 0 {
			stats["users"] = users
		}
		experimental["v2ray_api"] = map[string]any{
			"listen": opts.V2rayAPIListen,
			"stats":  stats,
		}
	}
	if len(experimental) > 0 {
		cfg["experimental"] = experimental
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return data, nil
}

func buildInbound(ib *model.SingboxInbound, clients []model.SingboxClient, opts Options) (map[string]any, error) {
	inbound := map[string]any{"type": ib.Protocol, "tag": ib.Tag}
	if ib.Protocol != "tun" && ib.Protocol != "cloudflared" && ib.Protocol != "direct" {
		listen := ib.Listen
		if listen == "" {
			listen = "0.0.0.0"
		}
		inbound["listen"] = listen
		inbound["listen_port"] = ib.Port
	}

	users := enabledClients(clients)
	if err := applyProtocolFields(inbound, ib, users); err != nil {
		return nil, err
	}
	if needsTLS(ib.Protocol) || ib.Security == "tls" || ib.Security == "reality" {
		tls, err := buildTLS(ib, opts)
		if err != nil {
			return nil, err
		}
		if tls != nil {
			inbound["tls"] = tls
		}
	}
	if transport := buildTransport(ib); transport != nil {
		inbound["transport"] = transport
	}
	if ib.Multiplex {
		mux := map[string]any{"enabled": true}
		if ib.MultiplexProtocol != "" {
			mux["protocol"] = ib.MultiplexProtocol
		}
		if ib.MultiplexMaxStreams > 0 {
			mux["max_streams"] = ib.MultiplexMaxStreams
		}
		inbound["multiplex"] = mux
	}
	if ib.Sniff {
		inbound["sniff"] = true
	}
	if ib.SniffOverrideDestination {
		inbound["sniff_override_destination"] = true
	}
	if ib.DomainStrategy != "" {
		inbound["domain_strategy"] = ib.DomainStrategy
	}
	if ib.Detour != "" {
		inbound["detour"] = ib.Detour
	}
	if ib.Protocol == "hysteria2" && ib.Masquerade != "" {
		inbound["masquerade"] = ib.Masquerade
	}
	if ib.Protocol == "anytls" {
		if ib.IdleCheckInterval != "" {
			inbound["idle_session_check_interval"] = ib.IdleCheckInterval
		}
		if ib.IdleTimeout != "" {
			inbound["idle_session_timeout"] = ib.IdleTimeout
		}
		if ib.MinIdleSession > 0 {
			inbound["min_idle_session"] = ib.MinIdleSession
		}
	}
	if ib.Protocol == "tuic" && ib.Heartbeat != "" {
		inbound["heartbeat"] = ib.Heartbeat
	}
	if err := mergeSettings(inbound, ib.Settings); err != nil {
		return nil, err
	}
	return inbound, nil
}

func enabledClients(clients []model.SingboxClient) []model.SingboxClient {
	out := make([]model.SingboxClient, 0, len(clients))
	for _, cl := range clients {
		if cl.Enable {
			out = append(out, cl)
		}
	}
	return out
}

func applyProtocolFields(inbound map[string]any, ib *model.SingboxInbound, users []model.SingboxClient) error {
	switch ib.Protocol {
	case "vless":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"uuid": firstNonEmpty(cl.UUID, cl.Name), "name": cl.Name, "flow": cl.Flow})
		})
	case "vmess":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"uuid": firstNonEmpty(cl.UUID, cl.Name), "name": cl.Name})
		})
	case "trojan":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"password": firstNonEmpty(cl.Password, cl.UUID), "name": cl.Name})
		})
	case "shadowsocks":
		inbound["method"] = ib.Method
		inbound["password"] = ib.Password
	case "hysteria2":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"password": firstNonEmpty(cl.Password, cl.UUID), "name": cl.Name})
		})
		if ib.UpMbps > 0 {
			inbound["up_mbps"] = ib.UpMbps
		}
		if ib.DownMbps > 0 {
			inbound["down_mbps"] = ib.DownMbps
		}
		if ib.ObfsPassword != "" {
			obfsType := ib.ObfsType
			if obfsType == "" {
				obfsType = "salamander"
			}
			inbound["obfs"] = map[string]any{"type": obfsType, "password": ib.ObfsPassword}
		}
	case "tuic":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"uuid": firstNonEmpty(cl.UUID, cl.Name), "password": cl.Password, "name": cl.Name})
		})
		if ib.CongestionControl != "" {
			inbound["congestion_control"] = ib.CongestionControl
		}
		if ib.ZeroRtt {
			inbound["zero_rtt_handshake"] = true
		}
	case "snell":
		version := parseVersion(ib.Version, 5)
		inbound["version"] = version
		inbound["psk"] = ib.Password
		if version == 5 && ib.ObfsType != "" {
			inbound["obfs_mode"] = ib.ObfsType
		}
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"name": cl.Name, "userkey": firstNonEmpty(cl.UUID, cl.Password)})
		})
	case "shadowtls":
		version := parseVersion(ib.Version, 3)
		inbound["version"] = version
		if version == 2 {
			inbound["password"] = ib.Password
		}
		handshakeServer := firstNonEmpty(ib.HandshakeServer, "www.bing.com")
		handshakePort := ib.HandshakePort
		if handshakePort == 0 {
			handshakePort = 443
		}
		inbound["handshake"] = map[string]any{"server": handshakeServer, "server_port": handshakePort}
		if ib.WildcardSni {
			inbound["wildcard_sni"] = true
		}
		if ib.StrictMode {
			inbound["strict_mode"] = true
		}
		if version == 3 {
			inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
				return dropEmpty(map[string]any{"name": cl.Name, "password": firstNonEmpty(cl.Password, cl.UUID)})
			})
		}
	case "anytls":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"name": cl.Name, "password": firstNonEmpty(cl.Password, cl.UUID)})
		})
		if scheme := anytlsPaddingScheme(ib); len(scheme) > 0 {
			inbound["padding_scheme"] = scheme
		}
	case "naive":
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"username": cl.Name, "password": cl.Password})
		})
	case "hysteria":
		inbound["up_mbps"] = ib.UpMbps
		inbound["down_mbps"] = ib.DownMbps
		if ib.ObfsPassword != "" {
			inbound["obfs"] = ib.ObfsPassword
		}
		inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
			return dropEmpty(map[string]any{"name": cl.Name, "auth_str": firstNonEmpty(cl.Password, cl.UUID)})
		})
	case "socks", "http":
		if len(users) > 0 {
			inbound["users"] = mapUsers(users, func(cl model.SingboxClient) map[string]any {
				return dropEmpty(map[string]any{"username": cl.Name, "password": cl.Password})
			})
		}
	case "tun":
		name := firstNonEmpty(ib.Tag, "tun0")
		inbound["interface_name"] = name
		address := strings.Split(firstNonEmpty(ib.TunAddress, "172.19.0.1/30"), ",")
		for i := range address {
			address[i] = strings.TrimSpace(address[i])
		}
		inbound["address"] = address
		mtu := ib.TunMtu
		if mtu == 0 {
			mtu = 9000
		}
		inbound["mtu"] = mtu
		inbound["stack"] = firstNonEmpty(ib.TunStack, "system")
	case "cloudflared":
		inbound["token"] = ib.CloudflaredToken
	case "direct":
		if ib.DirectNetwork != "" {
			inbound["network"] = ib.DirectNetwork
		}
	default:
		return fmt.Errorf("unsupported sing-box protocol: %s", ib.Protocol)
	}
	return nil
}

func needsTLS(protocol string) bool {
	switch protocol {
	case "hysteria2", "tuic", "anytls", "naive", "hysteria":
		return true
	}
	return false
}

func buildTLS(ib *model.SingboxInbound, opts Options) (map[string]any, error) {
	if ib.TlsId != nil {
		if template, ok := opts.TLS[*ib.TlsId]; ok && template != nil {
			tls := make(map[string]any, len(template)+1)
			for key, value := range template {
				tls[key] = value
			}
			tls["enabled"] = true
			return tls, nil
		}
	}
	tls := map[string]any{"enabled": true}
	if ib.Sni != "" {
		tls["server_name"] = ib.Sni
	}
	alpn := splitCSV(ib.Alpn)
	if len(alpn) == 0 && ib.Network == "h2" {
		alpn = []string{"h2", "http/1.1"}
	}
	if len(alpn) > 0 {
		tls["alpn"] = alpn
	}
	if ib.Security == "reality" {
		dest := ib.RealityDest
		host, port := splitHostPort(dest, 443)
		reality := map[string]any{
			"enabled":     true,
			"handshake":   map[string]any{"server": host, "server_port": port},
			"private_key": ib.RealityPrivateKey,
		}
		shortIds := splitCSV(ib.RealityShortIds)
		if len(shortIds) > 0 {
			reality["short_id"] = shortIds[0]
		}
		tls["reality"] = reality
		return tls, nil
	}
	certFile := firstNonEmpty(ib.CertFile, opts.CertFile)
	keyFile := firstNonEmpty(ib.KeyFile, opts.KeyFile)
	if certFile == "" || keyFile == "" {
		return nil, fmt.Errorf("tls requires a certificate and key file")
	}
	tls["certificate_path"] = certFile
	tls["key_path"] = keyFile
	return tls, nil
}

func buildTransport(ib *model.SingboxInbound) map[string]any {
	switch ib.Network {
	case "ws":
		transport := map[string]any{"type": "ws", "path": firstNonEmpty(ib.Path, "/ws")}
		if ib.HostHeader != "" {
			transport["headers"] = map[string]any{"Host": ib.HostHeader}
		}
		if ib.WsMaxEarlyData > 0 {
			transport["max_early_data"] = ib.WsMaxEarlyData
		}
		if ib.WsEarlyDataHeader != "" {
			transport["early_data_header_name"] = ib.WsEarlyDataHeader
		}
		return transport
	case "grpc":
		return map[string]any{"type": "grpc", "service_name": firstNonEmpty(ib.GrpcServiceName, ib.Path, "grpc")}
	case "h2":
		transport := map[string]any{"type": "http", "path": firstNonEmpty(ib.Path, "/")}
		if ib.HostHeader != "" {
			transport["host"] = []string{ib.HostHeader}
		}
		return transport
	case "httpupgrade":
		transport := map[string]any{"type": "httpupgrade", "path": firstNonEmpty(ib.Path, "/")}
		if ib.HostHeader != "" {
			transport["host"] = []string{ib.HostHeader}
		}
		return transport
	}
	return nil
}

func mergeSettings(inbound map[string]any, settings string) error {
	if strings.TrimSpace(settings) == "" {
		return nil
	}
	var extra map[string]any
	if err := json.Unmarshal([]byte(settings), &extra); err != nil {
		return fmt.Errorf("settings is not a JSON object: %w", err)
	}
	for key, value := range extra {
		if _, exists := inbound[key]; !exists {
			inbound[key] = value
		}
	}
	return nil
}

func mapUsers(users []model.SingboxClient, build func(model.SingboxClient) map[string]any) []any {
	out := make([]any, 0, len(users))
	for _, cl := range users {
		out = append(out, build(cl))
	}
	return out
}

func dropEmpty(values map[string]any) map[string]any {
	for key, value := range values {
		if s, ok := value.(string); ok && s == "" {
			delete(values, key)
		}
	}
	return values
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func parseVersion(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func splitHostPort(value string, fallbackPort int) (string, int) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fallbackPort
	}
	idx := strings.LastIndex(value, ":")
	if idx < 0 {
		return value, fallbackPort
	}
	port, err := strconv.Atoi(value[idx+1:])
	if err != nil {
		return value, fallbackPort
	}
	host := strings.Trim(value[:idx], "[]")
	return host, port
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
