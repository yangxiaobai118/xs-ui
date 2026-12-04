package nginx

import (
	"strings"
	"testing"
)

const handWrittenConfig = `user www-data;
worker_processes auto;

events {
    worker_connections 2048;
}

http {
    include /etc/nginx/mime.types;
    default_type application/octet-stream;

    map $http_upgrade $connection_upgrade {
        default upgrade;
        ''      close;
    }

    upstream panel {
        server 127.0.0.1:23849;
    }

    server {
        listen 80;
        listen [::]:80;
        server_name www.example.test;
        location ^~ /.well-known/acme-challenge/ {
            root /var/www/letsencrypt;
        }
        location / { return 301 https://$host$request_uri; }
    }

    # server { listen 8443; }

    server {
        listen 443 ssl;
        listen [::]:443 ssl;
        server_name www.example.test;
        ssl_certificate
            /usr/local/etc/xray/server.crt;
        ssl_certificate_key
            /usr/local/etc/xray/server.key;
        add_header X-Braces "a{b}c";
        location = /xray {
            proxy_pass http://127.0.0.1:55555;
        }
        location ^~ /managerxsui/ {
            proxy_pass http://127.0.0.1:23849;
        }
    }

    server {
        listen 8443 ssl;
        server_name internal.example.test;
    }
}

stream {
    server {
        listen 443;
    }
}
`

const managedInclude = "/etc/nginx/conf.d/xs-ui-front-http.conf"

func TestFrontBlocksKeepsOnlyPublicHTTPSites(t *testing.T) {
	blocks := FrontBlocks(handWrittenConfig, 80, 443)
	if len(blocks) != 2 {
		t.Fatalf("FrontBlocks returned %d blocks, want the hand-written 80 and 443 sites:\n%v", len(blocks), blocks)
	}
	if !strings.Contains(blocks[0], "listen 80;") || !strings.Contains(blocks[0], "server_name www.example.test;") {
		t.Fatalf("first block = %q, want the port 80 site", blocks[0])
	}
	if !strings.Contains(blocks[1], "listen 443 ssl;") || !strings.Contains(blocks[1], "location = /xray {") {
		t.Fatalf("second block = %q, want the port 443 site", blocks[1])
	}
	joined := strings.Join(blocks, "\n")
	for _, unwanted := range []string{"listen 8443", "upstream panel", "stream {"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("imported blocks contain %q, which is not a public vhost", unwanted)
		}
	}
}

func TestFrontBlocksReadsDefaultPortAs80(t *testing.T) {
	config := `http {
    server {
        server_name default.example.test;
        location / { return 204; }
    }
}`
	if blocks := FrontBlocks(config, 80); len(blocks) != 1 {
		t.Fatalf("FrontBlocks returned %d blocks, want the listen-less default server on 80", len(blocks))
	}
	if blocks := FrontBlocks(config, 443); len(blocks) != 0 {
		t.Fatalf("FrontBlocks returned %d blocks for 443, want none", len(blocks))
	}
}

func TestBlockCertificateReadsMultilineDirectives(t *testing.T) {
	blocks := FrontBlocks(handWrittenConfig, 80, 443)
	cert, key := BlockCertificate(blocks)
	if cert != "/usr/local/etc/xray/server.crt" || key != "/usr/local/etc/xray/server.key" {
		t.Fatalf("BlockCertificate = %q, %q; want the pair the 443 site already uses", cert, key)
	}
}

func TestEnsureFrontIncludeTakesOver(t *testing.T) {
	patched, changed, err := EnsureFrontInclude(handWrittenConfig, managedInclude)
	if err != nil {
		t.Fatalf("EnsureFrontInclude: %v", err)
	}
	if !changed {
		t.Fatal("EnsureFrontInclude returned unchanged, so the generated file would never load")
	}
	includeAt := strings.Index(patched, "include "+managedInclude+";")
	if includeAt < 0 {
		t.Fatalf("patched config has no include for %s", managedInclude)
	}
	if serverAt := strings.Index(patched, "server {"); serverAt >= 0 && includeAt > serverAt {
		t.Fatalf("the include sits after the first server block, so the hand-written site would win")
	}
	if mimeAt := strings.Index(patched, "include /etc/nginx/mime.types;"); mimeAt >= 0 && includeAt > mimeAt {
		t.Fatalf("the include sits after another http directive, want it first in http")
	}

	if _, addedAgain, err := EnsureFrontInclude(patched, managedInclude); err != nil || addedAgain {
		t.Fatalf("second EnsureFrontInclude = added %v, %v; want a no-op", addedAgain, err)
	}
	if !HasFrontInclude(patched, managedInclude) {
		t.Fatal("HasFrontInclude does not see the inserted include")
	}
}

func TestEnsureFrontIncludeLeavesExistingIncludeAlone(t *testing.T) {
	withGlob := strings.Replace(handWrittenConfig,
		"    include /etc/nginx/mime.types;",
		"    include /etc/nginx/conf.d/*.conf;\n    include /etc/nginx/mime.types;", 1)
	patched, changed, err := EnsureFrontInclude(withGlob, managedInclude)
	if err != nil {
		t.Fatalf("EnsureFrontInclude: %v", err)
	}
	if changed || patched != withGlob {
		t.Fatal("EnsureFrontInclude changed a file that already loads conf.d")
	}
	if !HasFrontInclude(withGlob, managedInclude) {
		t.Fatal("HasFrontInclude does not recognise the conf.d glob")
	}
}

func TestEnsureFrontIncludeRejectsMissingHTTP(t *testing.T) {
	if _, _, err := EnsureFrontInclude("events {\n}\n", managedInclude); err == nil {
		t.Fatal("EnsureFrontInclude accepted a file without an http block")
	}
}

func TestRemoveFrontIncludeRestoresTheHandWrittenFile(t *testing.T) {
	patched, _, err := EnsureFrontInclude(handWrittenConfig, managedInclude)
	if err != nil {
		t.Fatalf("EnsureFrontInclude: %v", err)
	}
	restored, changed := RemoveFrontInclude(patched)
	if !changed {
		t.Fatal("RemoveFrontInclude did not drop the include it added")
	}
	if restored != handWrittenConfig {
		t.Fatalf("config after remove differs from the original:\n%s", restored)
	}
}

func TestValidateExtraSitesRejectsMainContextContent(t *testing.T) {
	tests := []struct {
		name  string
		extra string
		want  string
	}{
		{"user", "server {\n    listen 80;\n}\nuser www-data;", `line 4: "user" is a main-context directive`},
		{"worker-processes", "worker_processes auto;", `line 1: "worker_processes" is a main-context directive`},
		{"pid", "server {\n    listen 80;\n}\n\npid /run/nginx.pid;", `line 5: "pid" is a main-context directive`},
		{"events-block", "events {\n    worker_connections 1024;\n}", `line 1: "events" is a main-context directive`},
		{"http-block", "http {\n    include /etc/nginx/mime.types;\n}", `line 1: "http" is a main-context directive`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateExtraSites(test.extra)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ValidateExtraSites(%q) = %v, want an error containing %q", test.extra, err, test.want)
			}
		})
	}
}

func TestValidateExtraSitesAcceptsHTTPLevelContent(t *testing.T) {
	extra := `# hand-maintained vhosts
server {
    listen 80;
    server_name example.com;
    location / { proxy_pass http://127.0.0.1:8080; }
}
map $http_upgrade $connection_upgrade {
    default upgrade;
}
upstream backend {
    server 127.0.0.1:8080;
}
log_format main '$remote_addr - $remote_user - $request';`
	if err := ValidateExtraSites(extra); err != nil {
		t.Fatalf("ValidateExtraSites(valid http content) = %v, want nil", err)
	}
}

func TestParseSiteHintsMirrorsTheCustomSites(t *testing.T) {
	extra := `
user www-data;
server {
    listen 80;
    server_name www.example.com;
    location / { return 301 https://$host$request_uri; }
}
server {
    listen 443 ssl;
    server_name www.example.com;
    ssl_certificate     /etc/ssl/front.crt;
    ssl_certificate_key /etc/ssl/front.key;
    location = /xray { proxy_pass http://127.0.0.1:55555; }
    location / {
        proxy_pass https://blog.example.com;
        proxy_set_header Host $host;
    }
}
server {
    listen 443 ssl;
    server_name other.example.com;
    location / { root /srv/other; }
}`
	hints := ParseSiteHints(extra)
	if hints.FallbackUpstream != "https://blog.example.com" {
		t.Fatalf("FallbackUpstream = %q, want the first location / proxy target", hints.FallbackUpstream)
	}
	if hints.CertFile != "/etc/ssl/front.crt" || hints.KeyFile != "/etc/ssl/front.key" {
		t.Fatalf("certificate hints = %q/%q, want the first ssl_certificate pair", hints.CertFile, hints.KeyFile)
	}
	if hints.FallbackRoot != "" {
		t.Fatalf("FallbackRoot = %q, want empty when the first matching server proxies", hints.FallbackRoot)
	}
}

func TestParseSiteHintsReadsStaticRoot(t *testing.T) {
	hints := ParseSiteHints("server {\n    listen 80;\n    location / { root /srv/site; }\n}")
	if hints.FallbackRoot != "/srv/site" || hints.FallbackUpstream != "" {
		t.Fatalf("hints = %+v, want only the static root", hints)
	}
}
