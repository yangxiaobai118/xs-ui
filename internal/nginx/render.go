package nginx

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// FrontData is everything the two generated files need: the single 443-entry
// row, the panel/subscription upstreams and the SNI routes.
type FrontData struct {
	Front       model.NginxFront
	PanelHost   string
	PanelPort   int
	PanelTLS    bool
	SubHost     string
	SubPort     int
	SubPath     string
	Routes      []model.NginxRoute
	ACMEWebroot string
	HTTP2Legacy bool
}

const managedHeader = "# managed by xs-ui - do not edit; changes are overwritten on the next apply"

func (d FrontData) httpPort() int  { return 80 }
func (d FrontData) httpsPort() int { return 443 }
func (d FrontData) httpMode() bool { return d.Front.Mode == "http" }

func (d FrontData) tlsListen(defaultServer bool) string {
	suffix := " ssl"
	if defaultServer {
		suffix += " default_server"
	}
	extra := ""
	if d.Front.HTTP2 {
		if d.HTTP2Legacy {
			suffix += " http2"
		} else {
			extra = "\n    http2 on;"
		}
	}
	if d.httpMode() {
		port := d.Front.HTTPSPort
		if port == 0 {
			port = d.httpsPort()
		}
		return fmt.Sprintf("    listen %d%s;%s", port, suffix, extra)
	}
	return fmt.Sprintf("    listen 127.0.0.1:%d%s;%s", d.Front.InternalTLSPort, suffix, extra)
}

// RenderHTTP builds the http-context file: ACME on 80, TLS on the internal
// loopback port for the panel and subscription hosts, then a fallback site.
func RenderHTTP(d FrontData) (string, error) {
	if d.Front.CertFile == "" || d.Front.KeyFile == "" {
		return "", fmt.Errorf("a certificate and key are required for the 443 front")
	}
	internal := d.Front.InternalTLSPort
	if !d.httpMode() && internal == 0 {
		return "", fmt.Errorf("internal TLS port is required")
	}
	var b strings.Builder
	b.WriteString(managedHeader + "\n\n")
	b.WriteString("map $http_upgrade $xs_ui_connection_upgrade {\n    default upgrade;\n    ''      close;\n}\n\n")

	httpPort := d.Front.HTTPPort
	if httpPort == 0 {
		httpPort = d.httpPort()
	}
	webroot := d.ACMEWebroot
	if webroot == "" {
		webroot = "/var/www/html"
	}
	fmt.Fprintf(&b, "server {\n    listen %d default_server;\n    server_name _;\n", httpPort)
	b.WriteString(serverOptions(d))
	fmt.Fprintf(&b, "    location ^~ /.well-known/acme-challenge/ {\n        root %s;\n        default_type text/plain;\n        try_files $uri =404;\n    }\n", webroot)
	b.WriteString("    location / { return 301 https://$host$request_uri; }\n}\n\n")

	tls := renderTLS(d.Front, d.Front.CertFile, d.Front.KeyFile)
	fmt.Fprintf(&b, "server {\n%s\n    server_name _;\n", d.tlsListen(true))
	b.WriteString(tls)
	b.WriteString(serverOptions(d))
	b.WriteString(fallbackBody(d, "    "))
	b.WriteString("}\n\n")

	if d.Front.PanelDomain != "" {
		fmt.Fprintf(&b, "server {\n%s\n    server_name %s;\n", d.tlsListen(false), d.Front.PanelDomain)
		b.WriteString(tls)
		b.WriteString(serverOptions(d))
		if d.Front.HSTS {
			b.WriteString("    add_header Strict-Transport-Security \"max-age=31536000; includeSubDomains\" always;\n")
		}
		panelHost := d.PanelHost
		if panelHost == "" {
			panelHost = "127.0.0.1"
		}
		panelScheme := "http"
		if d.PanelTLS {
			panelScheme = "https"
		}
		fmt.Fprintf(&b, "    location / {\n        proxy_pass %s://%s:%d;\n        proxy_http_version 1.1;\n", panelScheme, proxyHost(panelHost), d.PanelPort)
		if d.PanelTLS {
			b.WriteString("        proxy_ssl_verify off;\n")
		}
		b.WriteString("        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_set_header X-Forwarded-Host $host;\n        proxy_set_header Upgrade $http_upgrade;\n        proxy_set_header Connection $xs_ui_connection_upgrade;\n        proxy_read_timeout 86400s;\n        proxy_buffering off;\n    }\n}\n\n")
	}

	if d.Front.SubDomain != "" {
		subPath := d.SubPath
		if subPath == "" {
			subPath = "/sub/"
		}
		if !strings.HasPrefix(subPath, "/") {
			subPath = "/" + subPath
		}
		if !strings.HasSuffix(subPath, "/") {
			subPath += "/"
		}
		subHost := d.SubHost
		if subHost == "" {
			subHost = "127.0.0.1"
		}
		fmt.Fprintf(&b, "server {\n%s\n    server_name %s;\n", d.tlsListen(false), d.Front.SubDomain)
		b.WriteString(tls)
		b.WriteString(serverOptions(d))
		trimmedSubPath := strings.TrimSuffix(subPath, "/")
		if trimmedSubPath != "" && trimmedSubPath != "/" {
			fmt.Fprintf(&b, "    location = %s { return 301 %s; }\n", trimmedSubPath, subPath)
		}
		fmt.Fprintf(&b, "    location ^~ %s {\n        proxy_pass http://%s:%d;\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_buffering off;\n        add_header Cache-Control \"no-store\" always;\n    }\n    location / { return 404; }\n}\n\n", subPath, proxyHost(subHost), d.SubPort)
	}
	sites, err := renderHTTPSites(d, tls, internal)
	if err != nil {
		return "", err
	}
	b.WriteString(sites)
	return b.String(), nil
}

// renderTLS builds the TLS options block for one certificate pair.
func renderTLS(front model.NginxFront, cert, key string) string {
	block := fmt.Sprintf("    ssl_certificate     %s;\n    ssl_certificate_key %s;\n    ssl_protocols TLSv1.2 TLSv1.3;\n    ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384;\n    ssl_prefer_server_ciphers on;\n    ssl_session_cache shared:SSL:10m;\n    ssl_session_timeout 1d;\n    ssl_session_tickets off;\n", cert, key)
	if front.OCSP {
		block += "    ssl_stapling on;\n    ssl_stapling_verify on;\n    resolver 1.1.1.1 8.8.8.8 valid=300s;\n    resolver_timeout 5s;\n"
	}
	return block
}

// serverOptions carries the front's http-level options, but per server: nginx
// rejects a repeated directive, and the generated file shares the http context
// with a hand-written nginx.conf that may already set them.
func serverOptions(d FrontData) string {
	var b strings.Builder
	b.WriteString("    server_tokens off;\n    client_max_body_size 64m;\n")
	if d.Front.Gzip {
		b.WriteString("    gzip on;\n    gzip_min_length 1024;\n    gzip_types text/plain text/css text/xml application/json application/javascript application/xml image/svg+xml;\n")
	}
	return b.String()
}

// Location is one path-level reverse proxy inside an http route.
type Location struct {
	Path        string `json:"path"`
	Target      string `json:"target"`
	Root        string `json:"root"`
	Match       string `json:"match"`
	WebSocket   bool   `json:"websocket"`
	RewriteHost bool   `json:"rewriteHost"`
	RewriteBody bool   `json:"rewriteBody"`
}

func renderHTTPSites(d FrontData, tls string, internal int) (string, error) {
	var b strings.Builder
	for _, route := range sortedRoutes(d.Routes) {
		if !route.Enable || route.Kind != "http" || route.Domain == "" {
			continue
		}
		var locations []Location
		if strings.TrimSpace(route.Locations) != "" {
			if err := json.Unmarshal([]byte(route.Locations), &locations); err != nil {
				return "", fmt.Errorf("route %s locations: %w", route.Domain, err)
			}
		}
		fmt.Fprintf(&b, "server {\n%s\n    server_name %s;\n", d.tlsListen(false), route.Domain)
		routeTLS := tls
		if route.CertFile != "" && route.KeyFile != "" {
			routeTLS = renderTLS(d.Front, route.CertFile, route.KeyFile)
		}
		b.WriteString(routeTLS)
		b.WriteString(serverOptions(d))
		if d.Front.HSTS {
			b.WriteString("    add_header Strict-Transport-Security \"max-age=31536000; includeSubDomains\" always;\n")
		}
		hasRootLocation := false
		for _, location := range locations {
			if strings.TrimSpace(location.Path) == "/" && (location.Match == "" || location.Match == "prefix") {
				hasRootLocation = true
				break
			}
		}
		if !hasRootLocation {
			switch {
			case route.Root != "":
				fmt.Fprintf(&b, "    root %s;\n    index index.html;\n    location / { try_files $uri $uri/ =404; }\n", route.Root)
			case route.Backend != "":
				backendHost := proxyHostName(route.Backend)
				fmt.Fprintf(&b, "    location / {\n        proxy_pass %s;\n        proxy_set_header Host %s;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n%s    }\n", proxyTarget(route.Backend), backendHost, proxySSL(proxyTarget(route.Backend)))
			default:
				b.WriteString("    location / { return 404; }\n")
			}
		}
		for _, location := range locations {
			modifier := ""
			switch location.Match {
			case "exact":
				modifier = "= "
			case "regex":
				modifier = "~ "
			}
			fmt.Fprintf(&b, "    location %s%s {\n", modifier, location.Path)
			if location.Root != "" {
				fmt.Fprintf(&b, "        root %s;\n        try_files $uri $uri/ =404;\n", location.Root)
			} else {
				host := "$host"
				if location.RewriteHost {
					if parsed, err := url.Parse(location.Target); err == nil && parsed.Host != "" {
						host = parsed.Host
					}
				}
				fmt.Fprintf(&b, "        proxy_pass %s;\n        proxy_set_header Host %s;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n%s", proxyTarget(location.Target), host, proxySSL(proxyTarget(location.Target)))
				if location.RewriteBody {
					b.WriteString(subFilter(location.Target))
				}
				if location.WebSocket {
					b.WriteString("        proxy_http_version 1.1;\n        proxy_set_header Upgrade $http_upgrade;\n        proxy_set_header Connection $xs_ui_connection_upgrade;\n")
				}
			}
			b.WriteString("    }\n")
		}
		b.WriteString("}\n\n")
	}
	if strings.TrimSpace(d.Front.ExtraSites) != "" {
		b.WriteString("# extra sites (raw nginx http context)\n")
		b.WriteString(strings.TrimSpace(d.Front.ExtraSites))
		b.WriteString("\n\n")
	}
	return b.String(), nil
}

// proxyTarget accepts both host:port and full URLs. A bare value becomes https so
// public upstreams are encrypted by default; plain http must be spelled out.
func proxyTarget(raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	return "https://" + raw
}

// proxySSL enables SNI for https upstreams so virtual hosts resolve correctly.
func proxySSL(target string) string {
	if !strings.HasPrefix(target, "https://") {
		return ""
	}
	host := strings.TrimPrefix(target, "https://")
	host = strings.SplitN(host, "/", 2)[0]
	return fmt.Sprintf("        proxy_ssl_server_name on;\n        proxy_ssl_name %s;\n", host)
}

// subFilter rewrites the upstream host in HTML bodies to the public host.
func subFilter(target string) string {
	raw := strings.TrimPrefix(strings.TrimPrefix(target, "https://"), "http://")
	host := strings.SplitN(raw, "/", 2)[0]
	if host == "" {
		return ""
	}
	return fmt.Sprintf("        proxy_set_header Accept-Encoding \"\";\n        sub_filter \"%s\" \"$host\";\n        sub_filter_once off;\n", host)
}

func fallbackBody(d FrontData, indent string) string {
	if d.Front.FallbackUpstr != "" {
		// proxy_pass rejects a bare host; the shared helper defaults to https.
		target := proxyTarget(d.Front.FallbackUpstr)
		return fmt.Sprintf("%slocation / {\n%s    proxy_pass %s;\n%s    proxy_set_header Host %s;\n%s    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n%s%s}\n", indent, indent, target, indent, proxyHostName(d.Front.FallbackUpstr), indent, proxySSL(target), indent)
	}
	if d.Front.FallbackRoot != "" {
		return fmt.Sprintf("%sroot %s;\n%sindex index.html;\n%slocation / { try_files $uri $uri/ =404; }\n", indent, d.Front.FallbackRoot, indent, indent)
	}
	return indent + "return 444;\n"
}

// RenderStream builds the stream-context include: one 443 listener whose
// backend is chosen by the client SNI.
func RenderStream(d FrontData) (string, error) {
	if d.httpMode() {
		return managedHeader + "\n# http mode: 443 is served by the managed http file\n", nil
	}
	internal := d.Front.InternalTLSPort
	if internal == 0 {
		return "", fmt.Errorf("internal TLS port is required")
	}
	httpsPort := d.Front.HTTPSPort
	if httpsPort == 0 {
		httpsPort = d.httpsPort()
	}
	var b strings.Builder
	b.WriteString(managedHeader + "\n\n")
	b.WriteString("map $ssl_preread_server_name $xs_ui_front_backend {\n")
	if d.Front.PanelDomain != "" {
		fmt.Fprintf(&b, "    %s 127.0.0.1:%d;\n", d.Front.PanelDomain, internal)
	}
	if d.Front.SubDomain != "" {
		fmt.Fprintf(&b, "    %s 127.0.0.1:%d;\n", d.Front.SubDomain, internal)
	}
	for _, route := range sortedRoutes(d.Routes) {
		if route.Kind == "http" {
			continue
		}
		if !route.Enable || route.Domain == "" || route.Backend == "" {
			continue
		}
		fmt.Fprintf(&b, "    %s %s;\n", route.Domain, route.Backend)
	}
	fmt.Fprintf(&b, "    default 127.0.0.1:%d;\n}\n\n", internal)
	fmt.Fprintf(&b, "server {\n    listen %d;\n    proxy_pass $xs_ui_front_backend;\n    ssl_preread on;\n    proxy_connect_timeout 10s;\n    proxy_timeout 3600s;\n}\n", httpsPort)
	if d.Front.UDPForwards != "" {
		var forwards []struct {
			Port   int    `json:"port"`
			Target string `json:"target"`
		}
		if err := json.Unmarshal([]byte(d.Front.UDPForwards), &forwards); err == nil {
			for _, forward := range forwards {
				if forward.Port > 0 && strings.TrimSpace(forward.Target) != "" {
					fmt.Fprintf(&b, "server {\n    listen %d udp;\n    proxy_pass %s;\n    proxy_timeout 300s;\n}\n", forward.Port, strings.TrimSpace(forward.Target))
				}
			}
		}
	} else if d.Front.UDPPort > 0 && strings.TrimSpace(d.Front.UDPTarget) != "" {
		fmt.Fprintf(&b, "server {\n    listen %d udp;\n    proxy_pass %s;\n    proxy_timeout 300s;\n}\n", d.Front.UDPPort, strings.TrimSpace(d.Front.UDPTarget))
	}
	return b.String(), nil
}

func sortedRoutes(routes []model.NginxRoute) []model.NginxRoute {
	out := append([]model.NginxRoute(nil), routes...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Domain < out[j].Domain })
	return out
}

// EnsureStreamInclude makes nginx.conf pull in the generated stream file,
// creating a stream block only when the file has none.
func EnsureStreamInclude(conf, includePath string) (string, bool) {
	if strings.Contains(conf, includePath+";") {
		return conf, false
	}
	includeLine := "    include " + includePath + ";\n"
	idx := strings.Index(conf, "stream {")
	if idx >= 0 {
		insertAt := idx + len("stream {")
		if !strings.HasSuffix(conf[:insertAt], "\n") {
			insertAt++
		}
		return conf[:insertAt] + "\n" + includeLine + conf[insertAt:], true
	}
	trimmed := strings.TrimRight(conf, "\n")
	return trimmed + "\n\nstream {\n    include " + includePath + ";\n}\n", true
}

// proxyHost brackets IPv6 literals for the proxy_pass URL.
func proxyHost(host string) string {
	if strings.Count(host, ":") > 1 && !strings.HasPrefix(host, "[") {
		return "[" + host + "]"
	}
	return host
}

// proxyHostName is the Host header an upstream expects for an absolute target.
func proxyHostName(target string) string {
	raw := target
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if parsed, err := url.Parse(raw); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return target
}

// Validate checks the numeric and domain fields the renderer depends on.
func Validate(front model.NginxFront) error {
	if front.Mode != "" && front.Mode != "stream" && front.Mode != "http" {
		return fmt.Errorf("nginx mode must be stream or http")
	}
	if front.Enable && (front.CertFile == "" || front.KeyFile == "") {
		return fmt.Errorf("the 443 front needs a certificate and key")
	}
	for name, port := range map[string]int{"http": front.HTTPPort, "https": front.HTTPSPort, "internalTls": front.InternalTLSPort} {
		if port < 0 || port > 65535 {
			return fmt.Errorf("%s port %d is out of range", name, port)
		}
	}
	if front.HTTPPort != 0 && front.HTTPPort == front.HTTPSPort {
		return fmt.Errorf("http and https ports must differ")
	}
	if front.InternalTLSPort != 0 && (front.InternalTLSPort == front.HTTPSPort || front.InternalTLSPort == front.HTTPPort) {
		return fmt.Errorf("internal TLS port must differ from the public ports")
	}
	if front.UDPPort < 0 || front.UDPPort > 65535 {
		return fmt.Errorf("udp port %d is out of range", front.UDPPort)
	}
	if strings.TrimSpace(front.UDPForwards) != "" {
		var forwards []struct {
			Port   int    `json:"port"`
			Target string `json:"target"`
		}
		if err := json.Unmarshal([]byte(front.UDPForwards), &forwards); err != nil {
			return fmt.Errorf("udp forwards must be a JSON array")
		}
		seen := map[int]bool{}
		for _, forward := range forwards {
			if forward.Port < 1 || forward.Port > 65535 {
				return fmt.Errorf("udp port %d is out of range", forward.Port)
			}
			if seen[forward.Port] {
				return fmt.Errorf("duplicate udp port %d", forward.Port)
			}
			seen[forward.Port] = true
			target := strings.TrimSpace(forward.Target)
			if target == "" || strings.ContainsAny(target, " /;{}") {
				return fmt.Errorf("udp forward target must be host:port")
			}
		}
	}
	if front.UDPPort > 0 {
		target := strings.TrimSpace(front.UDPTarget)
		if target == "" || strings.ContainsAny(target, " /;{}") {
			return fmt.Errorf("udp forward target must be host:port")
		}
	}
	return nil
}
