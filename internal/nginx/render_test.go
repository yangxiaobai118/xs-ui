package nginx

import (
	"strings"
	"testing"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

func frontFixture() FrontData {
	return FrontData{
		Front: model.NginxFront{
			Id: 1, Enable: true, HTTPPort: 80, HTTPSPort: 443, InternalTLSPort: 8443,
			PanelDomain: "panel.example.com", SubDomain: "sub.example.com", SubPath: "/sub/",
			CertFile: "/etc/ssl/fullchain.pem", KeyFile: "/etc/ssl/key.pem", HSTS: true,
			FallbackRoot: "/var/www/html",
		},
		PanelPort: 2053,
		SubPort:   2096,
		Routes: []model.NginxRoute{
			{Domain: "hy.example.com", Backend: "127.0.0.1:20443", Enable: true},
			{Domain: "disabled.example.com", Backend: "127.0.0.1:1", Enable: false},
			{Domain: "aa.example.com", Backend: "127.0.0.1:30000", Enable: true},
		},
	}
}

func TestRenderStreamMapsSNIToBackends(t *testing.T) {
	out, err := RenderStream(frontFixture())
	if err != nil {
		t.Fatalf("RenderStream: %v", err)
	}
	for _, want := range []string{
		"panel.example.com 127.0.0.1:8443;",
		"sub.example.com 127.0.0.1:8443;",
		"aa.example.com 127.0.0.1:30000;",
		"hy.example.com 127.0.0.1:20443;",
		"default 127.0.0.1:8443;",
		"listen 443;",
		"ssl_preread on;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stream config missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "disabled.example.com") {
		t.Fatalf("disabled route leaked into the stream map:\n%s", out)
	}
}

func TestRenderHTTPProxiesPanelAndSubscriptions(t *testing.T) {
	out, err := RenderHTTP(frontFixture())
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	for _, want := range []string{
		"listen 80 default_server;",
		"location ^~ /.well-known/acme-challenge/",
		"listen 127.0.0.1:8443 ssl;",
		"server_name panel.example.com;",
		"proxy_pass http://127.0.0.1:2053;",
		"server_name sub.example.com;",
		"location ^~ /sub/ {",
		"proxy_pass http://127.0.0.1:2096;",
		"Strict-Transport-Security",
		"root /var/www/html;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("http config missing %q:\n%s", want, out)
		}
	}
}

func TestRenderHTTPKeepsSharedOptionsOutOfTheHTTPContext(t *testing.T) {
	data := frontFixture()
	data.Front.Gzip = true
	out, err := RenderHTTP(data)
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	// nginx rejects a repeated directive in the same context, and the generated
	// file sits inside a hand-written http block that may set the same options.
	for _, directive := range []string{"server_tokens off;", "client_max_body_size 64m;", "gzip on;"} {
		if strings.Contains(out, "\n"+directive+"\n") {
			t.Fatalf("the generated file sets %q in the http context", directive)
		}
		if !strings.Contains(out, "    "+directive) {
			t.Fatalf("the generated servers must still set %q", directive)
		}
	}
}

func TestEnsureStreamIncludeAppendsWhenNoBlockExists(t *testing.T) {
	conf := "worker_processes 1;\nhttp {\n}\n"
	out, changed := EnsureStreamInclude(conf, "/etc/nginx/xs-ui-stream.conf")
	if !changed {
		t.Fatal("missing stream include must be reported as a change")
	}
	if !strings.Contains(out, "stream {") || !strings.Contains(out, "include /etc/nginx/xs-ui-stream.conf;") {
		t.Fatalf("stream block not appended:\n%s", out)
	}

	again, changedAgain := EnsureStreamInclude(out, "/etc/nginx/xs-ui-stream.conf")
	if changedAgain || again != out {
		t.Fatal("include insertion must be idempotent")
	}
}

func TestEnsureStreamIncludeFillsExistingBlock(t *testing.T) {
	conf := "http {\n}\nstream {\n    resolver 1.1.1.1;\n}\n"
	out, changed := EnsureStreamInclude(conf, "/etc/nginx/xs-ui-stream.conf")
	if !changed {
		t.Fatal("existing stream block needs the include")
	}
	if !strings.Contains(out, "stream {\n\n    include /etc/nginx/xs-ui-stream.conf;\n    resolver 1.1.1.1;") {
		t.Fatalf("include not placed inside stream block:\n%s", out)
	}
}

func TestRenderHTTPRejectsMissingCertificate(t *testing.T) {
	data := frontFixture()
	data.Front.CertFile = ""
	if _, err := RenderHTTP(data); err == nil {
		t.Fatal("the 443 front must not render without a certificate")
	}
}

func TestValidateRejectsClashingPorts(t *testing.T) {
	front := frontFixture().Front
	front.InternalTLSPort = 443
	if err := Validate(front); err == nil {
		t.Fatal("internal TLS port must differ from the public https port")
	}
}

func TestRenderHTTPRouteLocations(t *testing.T) {
	front := model.NginxFront{HTTPPort: 80, HTTPSPort: 443, InternalTLSPort: 8443, CertFile: "/c.pem", KeyFile: "/k.pem", PanelDomain: "panel.test"}
	routes := []model.NginxRoute{{
		Domain: "app.test", Kind: "http", Enable: true,
		Locations: `[{"path":"/api/","target":"http://127.0.0.1:3000","websocket":true}]`,
	}}
	httpConf, err := RenderHTTP(FrontData{Front: front, PanelHost: "127.0.0.1", PanelPort: 2053, Routes: routes})
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	for _, want := range []string{"server_name app.test;", "location /api/ {", "proxy_pass http://127.0.0.1:3000;", "Upgrade $http_upgrade"} {
		if !strings.Contains(httpConf, want) {
			t.Fatalf("HTTP config missing %q\n%s", want, httpConf)
		}
	}
	stream, err := RenderStream(FrontData{Front: front, Routes: routes})
	if err != nil {
		t.Fatalf("RenderStream: %v", err)
	}
	if strings.Contains(stream, "app.test") {
		t.Fatalf("http route leaked into the stream map\n%s", stream)
	}
}

func TestRenderHTTPModeListensOn443(t *testing.T) {
	front := model.NginxFront{Mode: "http", HTTPPort: 80, HTTPSPort: 443, CertFile: "/c.pem", KeyFile: "/k.pem", PanelDomain: "panel.test"}
	httpConf, err := RenderHTTP(FrontData{Front: front, PanelHost: "127.0.0.1", PanelPort: 2053})
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	if !strings.Contains(httpConf, "listen 443 ssl;") {
		t.Fatalf("http mode must listen on 443\n%s", httpConf)
	}
	stream, err := RenderStream(FrontData{Front: front})
	if err != nil {
		t.Fatalf("RenderStream: %v", err)
	}
	if strings.Contains(stream, "listen 443") {
		t.Fatalf("http mode must not keep the stream listener\n%s", stream)
	}
}

func TestRenderHTTPDefaultsBareProxyTargetsToHTTPS(t *testing.T) {
	front := model.NginxFront{Mode: "http", HTTPPort: 80, HTTPSPort: 443, CertFile: "/c.pem", KeyFile: "/k.pem", FallbackUpstr: "blog.example.com"}
	routes := []model.NginxRoute{{Domain: "site.test", Kind: "http", Enable: true, Backend: "site.example.com"}}
	out, err := RenderHTTP(FrontData{Front: front, PanelHost: "127.0.0.1", PanelPort: 2053, Routes: routes})
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	for _, want := range []string{"proxy_pass https://blog.example.com;", "proxy_pass https://site.example.com;", "proxy_ssl_server_name on;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("http config missing %q\n%s", want, out)
		}
	}
}

func TestRenderHTTPKeepsExplicitHTTPProxyTargets(t *testing.T) {
	front := model.NginxFront{Mode: "http", HTTPPort: 80, HTTPSPort: 443, CertFile: "/c.pem", KeyFile: "/k.pem", FallbackUpstr: "http://legacy.example.com"}
	routes := []model.NginxRoute{{Domain: "site.test", Kind: "http", Enable: true, Backend: "http://127.0.0.1:3000"}}
	out, err := RenderHTTP(FrontData{Front: front, PanelHost: "127.0.0.1", PanelPort: 2053, Routes: routes})
	if err != nil {
		t.Fatalf("RenderHTTP: %v", err)
	}
	for _, want := range []string{"proxy_pass http://legacy.example.com;", "proxy_pass http://127.0.0.1:3000;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("http config missing the explicit http target %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "proxy_pass https://legacy.example.com;") {
		t.Fatalf("an explicit http target must not be upgraded to https\n%s", out)
	}
}
