package singbox

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ClientLink is one share link for a client of a sing-box inbound.
type ClientLink struct {
	ClientId int    `json:"clientId"`
	Name     string `json:"name"`
	Link     string `json:"link"`
}

// BuildLinks renders the standard share URI for every client the protocol
// can express; protocols without a standard URI (snell, shadowtls, tun,
// cloudflared, direct) return the sing-box outbound JSON instead.
// withTemplateTLS folds a TLS template's client options into a link without
// mutating the stored inbound.
func withTemplateTLS(inbound *model.SingboxInbound, tls map[string]any) *model.SingboxInbound {
	clone := *inbound
	if sni, ok := tls["server_name"].(string); ok && sni != "" {
		clone.Sni = sni
	}
	if reality, ok := tls["reality"].(map[string]any); ok {
		if enabled, _ := reality["enabled"].(bool); enabled {
			clone.Security = "reality"
			if key, ok := reality["public_key"].(string); ok && key != "" {
				clone.RealityPrivateKey = key
			}
			if sid, ok := reality["short_id"].(string); ok && sid != "" {
				clone.RealityShortIds = sid
			}
			return &clone
		}
	}
	clone.Security = "tls"
	return &clone
}

func sharePort(inbound *model.SingboxInbound) int {
	if inbound.FrontPort > 0 {
		return inbound.FrontPort
	}
	return inbound.Port
}

// fragmentEscape keeps spaces as %20; QueryEscape's "+" is shown literally by
// clients because it sits in the URL fragment, not the query.
func fragmentEscape(name string) string {
	return strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
}

func BuildLinks(inbound *model.SingboxInbound, clients []model.SingboxClient, host string, tlsTemplates ...map[string]any) []ClientLink {
	if inbound == nil {
		return nil
	}
	if len(tlsTemplates) > 0 && tlsTemplates[0] != nil {
		inbound = withTemplateTLS(inbound, tlsTemplates[0])
	}
	if host == "" {
		host = inbound.FrontDomain
	}
	if host == "" {
		host = inbound.Listen
	}
	if host == "" {
		host = "127.0.0.1"
	}
	out := make([]ClientLink, 0, len(clients))
	for _, client := range clients {
		if !client.Enable {
			continue
		}
		link := ""
		switch inbound.Protocol {
		case "vless":
			link = vlessLink(inbound, client, host)
		case "vmess":
			link = vmessLink(inbound, client, host)
		case "trojan":
			link = trojanLink(inbound, client, host)
		case "shadowsocks":
			link = shadowsocksLink(inbound, host)
		case "hysteria2":
			link = hysteria2Link(inbound, client, host)
		case "hysteria":
			link = hysteriaLink(inbound, client, host)
		case "tuic":
			link = tuicLink(inbound, client, host)
		case "anytls":
			link = anytlsLink(inbound, client, host)
		case "naive":
			link = naiveLink(inbound, client, host)
		case "socks":
			link = socksLink(client, host, sharePort(inbound))
		case "http":
			link = httpLink(client, host, sharePort(inbound))
		default:
			link = outboundJSON(inbound, client, host)
		}
		if link == "" {
			continue
		}
		out = append(out, ClientLink{ClientId: client.Id, Name: client.Name, Link: link})
	}
	return out
}

func vlessLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	uuid := firstNonEmpty(client.UUID, client.Name)
	params := baseTransportParams(inbound, host)
	params.Set("encryption", "none")
	if client.Flow != "" {
		params.Set("flow", client.Flow)
	}
	applySecurityParams(params, inbound)
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", uuid, host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func vmessLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	uuid := firstNonEmpty(client.UUID, client.Name)
	payload := map[string]any{
		"v": "2", "ps": linkName(inbound, client), "add": host, "port": strconv.Itoa(sharePort(inbound)),
		"id": uuid, "aid": "0", "scy": "auto", "net": networkName(inbound.Network), "type": "none",
		"host": inbound.HostHeader, "path": inbound.Path, "tls": "",
	}
	if inbound.Security == "tls" {
		payload["tls"] = "tls"
		payload["sni"] = firstNonEmpty(inbound.Sni, inbound.FrontDomain)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(data)
}

func trojanLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	password := firstNonEmpty(client.Password, client.UUID)
	params := baseTransportParams(inbound, host)
	applySecurityParams(params, inbound)
	return fmt.Sprintf("trojan://%s@%s:%d?%s#%s", url.QueryEscape(password), host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func shadowsocksLink(inbound *model.SingboxInbound, host string) string {
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(inbound.Method + ":" + inbound.Password))
	name := fragmentEscape(firstNonEmpty(inbound.Tag, "shadowsocks"))
	return fmt.Sprintf("ss://%s@%s:%d#%s", userinfo, host, sharePort(inbound), name)
}

func hysteria2Link(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	password := firstNonEmpty(client.Password, client.UUID)
	params := url.Values{}
	params.Set("sni", firstNonEmpty(inbound.Sni, inbound.FrontDomain))
	if inbound.ObfsPassword != "" {
		params.Set("obfs", firstNonEmpty(inbound.ObfsType, "salamander"))
		params.Set("obfs-password", inbound.ObfsPassword)
	}
	return fmt.Sprintf("hysteria2://%s@%s:%d?%s#%s", url.QueryEscape(password), host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func hysteriaLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	auth := firstNonEmpty(client.Password, client.UUID)
	params := url.Values{}
	params.Set("auth", auth)
	params.Set("sni", firstNonEmpty(inbound.Sni, inbound.FrontDomain))
	if inbound.UpMbps > 0 {
		params.Set("upmbps", strconv.Itoa(inbound.UpMbps))
	}
	if inbound.DownMbps > 0 {
		params.Set("downmbps", strconv.Itoa(inbound.DownMbps))
	}
	return fmt.Sprintf("hysteria://%s:%d?%s#%s", host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func tuicLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	uuid := firstNonEmpty(client.UUID, client.Name)
	password := client.Password
	params := url.Values{}
	params.Set("sni", firstNonEmpty(inbound.Sni, inbound.FrontDomain))
	params.Set("alpn", "h3")
	if inbound.CongestionControl != "" {
		params.Set("congestion_control", inbound.CongestionControl)
	}
	return fmt.Sprintf("tuic://%s:%s@%s:%d?%s#%s", uuid, url.QueryEscape(password), host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func anytlsLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	password := firstNonEmpty(client.Password, client.UUID)
	params := url.Values{}
	params.Set("sni", firstNonEmpty(inbound.Sni, inbound.FrontDomain))
	return fmt.Sprintf("anytls://%s@%s:%d?%s#%s", url.QueryEscape(password), host, sharePort(inbound), params.Encode(), fragmentEscape(linkName(inbound, client)))
}

func naiveLink(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	return fmt.Sprintf("naive+https://%s:%s@%s:%d#%s", fragmentEscape(client.Name), url.QueryEscape(client.Password), host, sharePort(inbound), fragmentEscape(linkName(inbound, client)))
}

func socksLink(client model.SingboxClient, host string, port int) string {
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(client.Name + ":" + client.Password))
	return fmt.Sprintf("socks://%s@%s:%d#%s", userinfo, host, port, fragmentEscape(client.Name))
}

func httpLink(client model.SingboxClient, host string, port int) string {
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(client.Name + ":" + client.Password))
	return fmt.Sprintf("http://%s@%s:%d#%s", userinfo, host, port, fragmentEscape(client.Name))
}

func outboundJSON(inbound *model.SingboxInbound, client model.SingboxClient, host string) string {
	outbound := map[string]any{
		"type": inbound.Protocol, "tag": linkName(inbound, client),
		"server": host, "server_port": sharePort(inbound),
	}
	if client.Password != "" {
		outbound["password"] = client.Password
	}
	if client.UUID != "" {
		outbound["uuid"] = client.UUID
	}
	data, err := json.Marshal(outbound)
	if err != nil {
		return ""
	}
	return string(data)
}

func baseTransportParams(inbound *model.SingboxInbound, _ string) url.Values {
	params := url.Values{}
	params.Set("type", networkName(inbound.Network))
	if inbound.Path != "" {
		params.Set("path", inbound.Path)
	}
	if inbound.HostHeader != "" {
		params.Set("host", inbound.HostHeader)
	}
	if inbound.Network == "grpc" {
		params.Set("serviceName", firstNonEmpty(inbound.Path, "grpc"))
	}
	return params
}

func applySecurityParams(params url.Values, inbound *model.SingboxInbound) {
	if inbound.Security == "tls" || inbound.Security == "reality" {
		params.Set("security", inbound.Security)
		params.Set("sni", firstNonEmpty(inbound.Sni, inbound.FrontDomain))
	}
	if inbound.Security == "reality" {
		params.Set("fp", "chrome")
		params.Set("pbk", inbound.RealityPrivateKey)
		shortId := strings.Split(inbound.RealityShortIds, ",")[0]
		if shortId != "" {
			params.Set("sid", strings.TrimSpace(shortId))
		}
		if inbound.RealityDest != "" {
			params.Set("dest", inbound.RealityDest)
		}
	}
	if inbound.Network == "ws" {
		params.Set("path", firstNonEmpty(inbound.Path, "/ws"))
	}
	if inbound.Network == "h2" || inbound.Network == "httpupgrade" {
		params.Set("path", firstNonEmpty(inbound.Path, "/"))
	}
}

func networkName(network string) string {
	if network == "" {
		return "tcp"
	}
	return network
}

func linkName(inbound *model.SingboxInbound, client model.SingboxClient) string {
	return firstNonEmpty(inbound.Tag, client.Name, inbound.Protocol)
}
