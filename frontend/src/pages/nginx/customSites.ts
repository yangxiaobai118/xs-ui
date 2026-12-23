// The 443 topology reads the panel's rendered http config: that is the final
// server set (generated + custom), so the table matches what nginx will load.
export interface RenderedLocation {
  path: string;
  target: string;
  kind: 'proxy' | 'static' | 'redirect' | 'other';
}

export interface RenderedSite {
  domain: string;
  listen: string;
  backend: string;
  locations: RenderedLocation[];
}

interface Token {
  word?: string;
  ch?: string;
}

function tokenize(text: string): Token[] {
  const tokens: Token[] = [];
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (/\s/.test(ch)) {
      i += 1;
      continue;
    }
    if (ch === '#') {
      while (i < text.length && text[i] !== '\n') i += 1;
      continue;
    }
    if (ch === '{' || ch === '}' || ch === ';') {
      tokens.push({ ch });
      i += 1;
      continue;
    }
    if (ch === '"' || ch === "'") {
      const quote = ch;
      const start = i;
      i += 1;
      while (i < text.length) {
        if (text[i] === '\\') {
          i += 2;
          continue;
        }
        if (text[i] === quote) {
          i += 1;
          break;
        }
        i += 1;
      }
      tokens.push({ word: text.slice(start, i) });
      continue;
    }
    const start = i;
    while (i < text.length && !/[\s{};#"']/.test(text[i])) i += 1;
    tokens.push({ word: text.slice(start, i) });
  }
  return tokens;
}

function matchingBrace(tokens: Token[], open: number): number {
  let depth = 0;
  for (let i = open; i < tokens.length; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') {
      depth -= 1;
      if (depth === 0) return i;
    }
  }
  return -1;
}

function directiveArgs(tokens: Token[], from: number, to: number, name: string): string[] {
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== name) continue;
    const args: string[] = [];
    for (let j = i + 1; j < to && tokens[j].ch !== ';'; j += 1) {
      if (tokens[j].word) args.push(tokens[j].word as string);
    }
    return args;
  }
  return [];
}

function isModifier(word: string | undefined): boolean {
  return word === '=' || word === '~' || word === '~*' || word === '^~';
}

// listenPort reports the port a listen argument binds; a bare server defaults to 80.
function listenPort(values: string[]): string {
  const address = values[0] ?? '';
  if (!address) return '80';
  if (/^\d+$/.test(address)) return address;
  const withoutBrackets = address.replace(/^\[[^\]]*\]/, '');
  const port = withoutBrackets.slice(withoutBrackets.lastIndexOf(':') + 1);
  return /^\d+$/.test(port) ? port : address;
}

function readLocations(tokens: Token[], from: number, to: number): RenderedLocation[] {
  const locations: RenderedLocation[] = [];
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'location') continue;
    let j = i + 1;
    const modifier = isModifier(tokens[j]?.word) ? (tokens[j]?.word as string) : '';
    if (modifier) j += 1;
    const path = tokens[j]?.word ?? '';
    if (!path || tokens[j + 1]?.ch !== '{') continue;
    const close = matchingBrace(tokens, j + 1);
    if (close < 0 || close > to) continue;
    const proxy = directiveArgs(tokens, j + 2, close, 'proxy_pass')[0] ?? '';
    const root = directiveArgs(tokens, j + 2, close, 'root')[0] ?? '';
    const redirect = directiveArgs(tokens, j + 2, close, 'return').join(' ');
    locations.push({
      path: modifier ? `${modifier} ${path}` : path,
      target: proxy || root || redirect || '—',
      kind: proxy ? 'proxy' : root ? 'static' : redirect ? 'redirect' : 'other',
    });
    i = close;
  }
  return locations;
}

function readServer(tokens: Token[], from: number, to: number): RenderedSite {
  const listen = listenPort(directiveArgs(tokens, from, to, 'listen'));
  const locations = readLocations(tokens, from, to);
  const rootLocation = locations.find((entry) => entry.path === '/');
  const proxied = locations.find((entry) => entry.kind === 'proxy');
  const backend =
    rootLocation?.kind === 'proxy'
      ? rootLocation.target
      : (proxied?.target ?? rootLocation?.target ?? 'redirect');
  return {
    domain: directiveArgs(tokens, from, to, 'server_name').join(' ') || '_',
    listen,
    backend,
    locations,
  };
}

// parseConfigSites lists every server block in nginx load order; the first block
// for a listen/domain pair wins, which is how nginx resolves a duplicate name.
export function parseConfigSites(config: string): RenderedSite[] {
  const tokens = tokenize(config ?? '');
  const sites: RenderedSite[] = [];
  const seen = new Set<string>();
  let depth = 0;
  for (let i = 0; i < tokens.length; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'server' || tokens[i + 1]?.ch !== '{') continue;
    const close = matchingBrace(tokens, i + 1);
    if (close < 0) break;
    const site = readServer(tokens, i + 2, close);
    const key = `${site.listen}:${site.domain.toLowerCase()}`;
    if (!seen.has(key)) {
      seen.add(key);
      sites.push(site);
    }
    i = close;
  }
  return sites;
}

export interface RenderedStreamSite {
  domain: string;
  backend: string;
}

// parseStreamSites reads the single SNI map the stream front renders. The
// explicit route table cannot show the entries that come from front domains or
// inbounds, so the topology reads the final map instead.
export function parseStreamSites(config: string): RenderedStreamSite[] {
  const map = /map\s+\$ssl_preread_server_name\s+\$xs_ui_front_backend\s*\{([\s\S]*?)\}/m.exec(
    config ?? '',
  );
  if (!map) return [];
  return map[1]
    .split(';')
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
    .map((line) => {
      const [domain, ...rest] = line.split(/\s+/);
      return { domain: domain ?? '', backend: rest.join(' ') };
    })
    .filter((site) => site.domain && site.backend);
}
