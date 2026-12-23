import { describe, expect, it } from 'vitest';

import { parseConfigSites, parseStreamSites } from '@/pages/nginx/customSites';

// The fixture mirrors the rendered xs-ui front: a generated 80 catch-all, a
// generated 443 catch-all, a panel vhost, then the custom server blocks. The
// duplicate www block models a hand-written original that the include shadows.
const config = `
# managed by xs-ui - do not edit; changes are overwritten on the next apply
map $http_upgrade $xs_ui_connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    listen 80 default_server;
    server_name _;
    location ^~ /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://$host$request_uri; }
}

server {
    listen 443 ssl default_server;
    server_name _;
    location / { proxy_pass https://bing.example.com; }
}

server {
    listen 443 ssl;
    server_name panel.example.com;
    location / { proxy_pass http://127.0.0.1:2053; }
}

# extra sites (raw nginx http context)
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name www.example.com;
    location = /xray { proxy_pass http://127.0.0.1:55555; }
    location / { proxy_pass https://blog.example.com; }
}

server {
    listen 443 ssl;
    server_name www.example.com;
    location / { return 444; }
}
`;

describe('parseConfigSites', () => {
  it('lists every server from the rendered config in load order', () => {
    const sites = parseConfigSites(config);
    expect(sites.map((site) => site.domain)).toEqual([
      '_',
      '_',
      'panel.example.com',
      'www.example.com',
    ]);
    expect(sites.map((site) => site.listen)).toEqual(['80', '443', '443', '443']);
  });

  it('keeps the first duplicate server_name, matching nginx resolution', () => {
    const sites = parseConfigSites(config);
    const www = sites.filter((site) => site.domain === 'www.example.com');
    expect(www).toHaveLength(1);
    expect(www[0]?.backend).toBe('https://blog.example.com');
  });

  it('keeps every location so the whole chain is visible', () => {
    const sites = parseConfigSites(config);
    const www = sites.find((site) => site.domain === 'www.example.com');
    expect(www?.locations).toEqual([
      { path: '= /xray', target: 'http://127.0.0.1:55555', kind: 'proxy' },
      { path: '/', target: 'https://blog.example.com', kind: 'proxy' },
    ]);
  });

  it('reports the generated fallback and static root choices', () => {
    const sites = parseConfigSites(config);
    expect(sites[0]?.backend).toBe('301 https://$host$request_uri');
    expect(sites[1]?.backend).toBe('https://bing.example.com');
    expect(sites[0]?.locations[0]).toEqual({
      path: '^~ /.well-known/acme-challenge/',
      target: '/var/www/html',
      kind: 'static',
    });
  });

  it('falls back to port 80 when a server has no listen, and reads a bound address', () => {
    const sites = parseConfigSites(`
server { server_name plain.example.com; location / { return 301 https://$host; } }
server { listen 127.0.0.1:8443 ssl; server_name internal.example.com; location / { return 444; } }
`);
    expect(sites.map((site) => site.listen)).toEqual(['80', '8443']);
  });

  it('ignores comments and non-server blocks', () => {
    expect(parseConfigSites('# server { listen 443 ssl; server_name fake.example.com; }')).toEqual(
      [],
    );
  });
});

describe('parseStreamSites', () => {
  it('reads every SNI map entry including default and auto routes', () => {
    const stream = `
      map $ssl_preread_server_name $xs_ui_front_backend {
        jpsub.example.com 127.0.0.1:8443;
        jpanytls.example.com 127.0.0.1:8444;
        default 127.0.0.1:8443;
      }
      server { listen 443; proxy_pass $xs_ui_front_backend; }
    `;
    expect(parseStreamSites(stream)).toEqual([
      { domain: 'jpsub.example.com', backend: '127.0.0.1:8443' },
      { domain: 'jpanytls.example.com', backend: '127.0.0.1:8444' },
      { domain: 'default', backend: '127.0.0.1:8443' },
    ]);
  });

  it('returns an empty list when the front is not in stream mode', () => {
    expect(parseStreamSites('# http mode')).toEqual([]);
  });
});
