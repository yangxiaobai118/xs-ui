package singbox

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ProtocolSpec is one row of the protocol matrix: which transports and
// securities are legal, and which inbound-level columns are required.
type ProtocolSpec struct {
	Name       string   `json:"name"`
	Transports []string `json:"transports"`
	Securities []string `json:"securities"`
	Needs      []string `json:"needs"`
}

var protocolSpecs = map[string]ProtocolSpec{
	"vless":       {Name: "vless", Transports: []string{"tcp", "ws", "grpc", "h2", "httpupgrade"}, Securities: []string{"none", "tls", "reality"}},
	"vmess":       {Name: "vmess", Transports: []string{"tcp", "ws", "grpc", "h2", "httpupgrade"}, Securities: []string{"none", "tls"}},
	"trojan":      {Name: "trojan", Transports: []string{"tcp", "ws", "grpc", "h2", "httpupgrade"}, Securities: []string{"tls"}},
	"shadowsocks": {Name: "shadowsocks", Transports: []string{"tcp"}, Securities: []string{"none"}, Needs: []string{"method", "password"}},
	"socks":       {Name: "socks", Transports: []string{"tcp"}, Securities: []string{"none"}},
	"http":        {Name: "http", Transports: []string{"tcp"}, Securities: []string{"none"}},
	"hysteria2":   {Name: "hysteria2", Transports: []string{"quic"}, Securities: []string{"tls"}},
	"tuic":        {Name: "tuic", Transports: []string{"quic"}, Securities: []string{"tls"}},
	"snell":       {Name: "snell", Transports: []string{"tcp"}, Securities: []string{"none"}, Needs: []string{"version", "psk"}},
	"shadowtls":   {Name: "shadowtls", Transports: []string{"tcp"}, Securities: []string{"none"}, Needs: []string{"version"}},
	"anytls":      {Name: "anytls", Transports: []string{"tcp"}, Securities: []string{"tls"}},
	"naive":       {Name: "naive", Transports: []string{"tcp"}, Securities: []string{"tls"}},
	"hysteria":    {Name: "hysteria", Transports: []string{"quic"}, Securities: []string{"tls"}, Needs: []string{"upMbps", "downMbps"}},
	"tun":         {Name: "tun", Transports: []string{"tcp"}, Securities: []string{"none"}},
	"cloudflared": {Name: "cloudflared", Transports: []string{"tcp"}, Securities: []string{"none"}, Needs: []string{"token"}},
	"direct":      {Name: "direct", Transports: []string{"tcp"}, Securities: []string{"none"}},
}

// ProtocolNames lists the matrix in display order.
func ProtocolNames() []string {
	names := make([]string, 0, len(protocolSpecs))
	for name := range protocolSpecs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ProtocolSpecFor returns the matrix row for a protocol name.
func ProtocolSpecFor(name string) (ProtocolSpec, bool) {
	spec, ok := protocolSpecs[name]
	return spec, ok
}

// ValidateInbound rejects a protocol/transport/security combination the core
// would refuse at config load, so the form reports it before a restart.
func ValidateInbound(ib *model.SingboxInbound) error {
	if ib == nil {
		return fmt.Errorf("inbound is required")
	}
	spec, ok := protocolSpecs[ib.Protocol]
	if !ok {
		return fmt.Errorf("unsupported sing-box protocol: %s", ib.Protocol)
	}
	if strings.TrimSpace(ib.Tag) == "" {
		return fmt.Errorf("tag is required")
	}
	security := ib.Security
	if security == "" {
		security = "none"
	}
	if !contains(spec.Securities, security) {
		return fmt.Errorf("%s does not support %s security (allowed: %s)", ib.Protocol, security, strings.Join(spec.Securities, ", "))
	}
	network := ib.Network
	if network == "" {
		network = spec.Transports[0]
	}
	if !contains(spec.Transports, network) {
		return fmt.Errorf("%s does not support the %s transport (allowed: %s)", ib.Protocol, network, strings.Join(spec.Transports, ", "))
	}
	if ib.Protocol != "tun" && ib.Protocol != "cloudflared" && ib.Protocol != "direct" {
		if ib.Port < 1 || ib.Port > 65535 {
			return fmt.Errorf("%s needs a listen port between 1 and 65535", ib.Protocol)
		}
	}
	for _, need := range spec.Needs {
		if strings.TrimSpace(needValue(ib, need)) == "" {
			return fmt.Errorf("%s requires %s", ib.Protocol, need)
		}
	}
	if security == "reality" && strings.TrimSpace(ib.RealityPrivateKey) == "" {
		return fmt.Errorf("reality requires a private key")
	}
	if security == "reality" && strings.TrimSpace(ib.RealityDest) == "" {
		return fmt.Errorf("reality requires a handshake destination")
	}
	if ib.Protocol == "anytls" && strings.EqualFold(strings.TrimSpace(ib.PaddingMode), "custom") {
		var lines []string
		if err := json.Unmarshal([]byte(ib.PaddingScheme), &lines); err != nil || len(lines) == 0 {
			return fmt.Errorf("anytls padding scheme must be a non-empty JSON array")
		}
	}
	return nil
}

func needValue(ib *model.SingboxInbound, need string) string {
	switch need {
	case "method":
		return ib.Method
	case "password", "psk":
		return ib.Password
	case "version":
		return ib.Version
	case "upMbps":
		if ib.UpMbps > 0 {
			return "set"
		}
		return ""
	case "downMbps":
		if ib.DownMbps > 0 {
			return "set"
		}
		return ""
	case "token":
		return ib.CloudflaredToken
	}
	return ""
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
