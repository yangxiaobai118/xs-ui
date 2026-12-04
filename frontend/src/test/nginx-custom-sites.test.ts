import { describe, expect, it } from 'vitest';

import { parseCustomSites } from '@/pages/nginx/customSites';

// The fixture is the real shape the panel user pasted: an 80 redirect, a www
// vhost that proxies the site over https, and a panel vhost with only a
// prefixed location.
const config = `
# ================= 80: ACME + redirect =================
server {
    listen 80;
    listen [::]:80;
    server_name www.example.com;

    location ^~ /.well-known/acme-challenge/ {
        root /var/www/letsencrypt;
    }

    location / {
        return 301 https://$host$request_uri;
    }
}

# ================= 443: site =================
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name www.example.com;

    ssl_certificate     /etc/ssl/front.crt;
    ssl_certificate_key /etc/ssl/front.key;

    location = /xray {
        proxy_pass http://127.0.0.1:55555;
    }

    location / {
        proxy_pass https://blog.example.com;
        proxy_set_header Host $host;
    }
}

# ================= 443: panel =================
server {
    listen 443 ssl;
    server_name manager.example.com;

    location = /managerxsui { return 301 /managerxsui/; }

    location ^~ /managerxsui/ {
        proxy_pass http://127.0.0.1:23849;
    }
}
`;

describe('parseCustomSites', () => {
  it('lists only the 443 server blocks with the backend each one serves', () => {
    const sites = parseCustomSites(config);
    expect(sites.map((site) => site.domain)).toEqual(['www.example.com', 'manager.example.com']);
    expect(sites[0]?.backend).toBe('https://blog.example.com');
    expect(sites[1]?.backend).toBe('http://127.0.0.1:23849');
    expect(sites.every((site) => site.kind === 'custom')).toBe(true);
  });

  it('keeps every location so the whole chain is visible', () => {
    const sites = parseCustomSites(config);
    expect(sites[0]?.locations).toEqual([
      { path: '= /xray', target: 'http://127.0.0.1:55555', kind: 'proxy' },
      { path: '/', target: 'https://blog.example.com', kind: 'proxy' },
    ]);
    expect(sites[1]?.locations).toEqual([
      { path: '= /managerxsui', target: '301 /managerxsui/', kind: 'redirect' },
      { path: '^~ /managerxsui/', target: 'http://127.0.0.1:23849', kind: 'proxy' },
    ]);
  });

  it('does not mistake a prefixed location or an ACME redirect for the site backend', () => {
    const sites = parseCustomSites(config);
    expect(sites[0]?.backend).not.toBe('http://127.0.0.1:55555');
    expect(sites[0]?.backend).not.toBe('redirect');
  });

  it('reports a static root when the site serves files', () => {
    const sites = parseCustomSites(
      'server {\n listen 443 ssl;\n server_name static.example.com;\n location / { root /srv/site; }\n}',
    );
    expect(sites[0]).toEqual({
      domain: 'static.example.com',
      backend: '/srv/site',
      kind: 'custom',
      locations: [{ path: '/', target: '/srv/site', kind: 'static' }],
    });
  });

  it('ignores comments, non-server blocks and plain http servers', () => {
    const sites = parseCustomSites(`
# server { listen 443 ssl; server_name fake.example.com; }
map $http_upgrade $connection_upgrade { default upgrade; }
server { listen 80; server_name plain.example.com; location / { return 301 https://$host; } }
`);
    expect(sites).toEqual([]);
  });
});
