// The 443 topology has to show what the custom server config actually serves,
// including every location, because those vhosts never become route rows.
export interface CustomLocation {
  path: string;
  target: string;
  kind: 'proxy' | 'static' | 'redirect' | 'other';
}

export interface CustomSite {
  domain: string;
  backend: string;
  kind: 'custom';
  locations: CustomLocation[];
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

// firstDirective returns the first argument of name inside a block body.
function firstDirective(tokens: Token[], from: number, to: number, name: string): string {
  return directiveArgs(tokens, from, to, name)[0] ?? '';
}

function listensOn443(tokens: Token[], from: number, to: number): boolean {
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'listen') continue;
    const values: string[] = [];
    for (let j = i + 1; j < to && tokens[j].ch !== ';'; j += 1) {
      if (tokens[j].word) values.push(tokens[j].word as string);
    }
    const address = values[0] ?? '';
    // listen 443 / [::]:443 / 127.0.0.1:443, or any address with ssl.
    if (address.endsWith(':443') || address === '443') return true;
    if (values.includes('ssl') && address !== '80' && !address.endsWith(':80')) return true;
  }
  return false;
}

function isModifier(word: string | undefined): boolean {
  return word === '=' || word === '~' || word === '~*' || word === '^~';
}

function readLocations(tokens: Token[], from: number, to: number): CustomLocation[] {
  const locations: CustomLocation[] = [];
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
    const proxy = firstDirective(tokens, j + 2, close, 'proxy_pass');
    const root = firstDirective(tokens, j + 2, close, 'root');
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

function readServer(tokens: Token[], from: number, to: number): CustomSite | null {
  if (!listensOn443(tokens, from, to)) return null;
  const locations = readLocations(tokens, from, to);
  const rootLocation = locations.find((entry) => entry.path === '/');
  const proxied = locations.find((entry) => entry.kind === 'proxy');
  const backend =
    rootLocation?.kind === 'proxy'
      ? rootLocation.target
      : (proxied?.target ?? rootLocation?.target ?? 'redirect');
  const domain = directiveArgs(tokens, from, to, 'server_name').join(' ') || '_';
  return { domain, backend, kind: 'custom', locations };
}

export function parseCustomSites(extra: string): CustomSite[] {
  const tokens = tokenize(extra ?? '');
  const sites: CustomSite[] = [];
  let depth = 0;
  for (let i = 0; i < tokens.length; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'server' || tokens[i + 1]?.ch !== '{') continue;
    const close = matchingBrace(tokens, i + 1);
    if (close < 0) break;
    const site = readServer(tokens, i + 2, close);
    if (site) sites.push(site);
    i = close;
  }
  return sites;
}
