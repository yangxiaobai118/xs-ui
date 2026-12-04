// The 443 topology has to show what the custom server config actually serves:
// its server blocks never become route rows, so the table would stay empty.
export interface CustomSite {
  domain: string;
  backend: string;
  kind: 'custom';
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

// firstDirective returns the first argument of name inside a block body.
function firstDirective(tokens: Token[], from: number, to: number, name: string): string {
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== name) continue;
    return tokens[i + 1]?.word ?? '';
  }
  return '';
}

// directiveValue joins every argument of name until the terminating semicolon.
function directiveValue(tokens: Token[], from: number, to: number, name: string): string {
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== name) continue;
    const values: string[] = [];
    for (let j = i + 1; j < to && tokens[j].ch !== ';'; j += 1) {
      if (tokens[j].word) values.push(tokens[j].word as string);
    }
    return values.join(' ');
  }
  return '';
}

function listensOn443(tokens: Token[], from: number, to: number): boolean {
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'listen') continue;
    const args: string[] = [];
    for (let j = i + 1; j < to && tokens[j].ch !== ';'; j += 1) {
      if (tokens[j].word) args.push(tokens[j].word as string);
    }
    const address = args[0] ?? '';
    // listen 443 / [::]:443 / 127.0.0.1:443, or any address with ssl.
    if (address.endsWith(':443') || address === '443') return true;
    if (args.includes('ssl') && address !== '80' && !address.endsWith(':80')) return true;
  }
  return false;
}

interface LocationInfo {
  path: string;
  proxy: string;
  root: string;
}

function readLocations(tokens: Token[], from: number, to: number): LocationInfo[] {
  const locations: LocationInfo[] = [];
  let depth = 0;
  for (let i = from; i < to; i += 1) {
    if (tokens[i].ch === '{') depth += 1;
    if (tokens[i].ch === '}') depth -= 1;
    if (depth !== 0 || tokens[i].word !== 'location') continue;
    let j = i + 1;
    while (
      j < to &&
      (tokens[j].word === '=' ||
        tokens[j].word === '~' ||
        tokens[j].word === '~*' ||
        tokens[j].word === '^~')
    ) {
      j += 1;
    }
    const path = tokens[j]?.word ?? '';
    if (!path || tokens[j + 1]?.ch !== '{') continue;
    const close = matchingBrace(tokens, j + 1);
    if (close < 0 || close > to) continue;
    locations.push({
      path,
      proxy: firstDirective(tokens, j + 2, close, 'proxy_pass'),
      root: firstDirective(tokens, j + 2, close, 'root'),
    });
    i = close;
  }
  return locations;
}

function readServer(tokens: Token[], from: number, to: number): CustomSite | null {
  if (!listensOn443(tokens, from, to)) return null;
  const locationInfos = readLocations(tokens, from, to);
  const rootLocation = locationInfos.find((entry) => entry.path === '/');
  const proxied = locationInfos.find((entry) => entry.proxy);
  const backend =
    rootLocation?.proxy ||
    proxied?.proxy ||
    rootLocation?.root ||
    locationInfos.find((entry) => entry.root)?.root ||
    'redirect';
  const domain = directiveValue(tokens, from, to, 'server_name') || '_';
  return { domain, backend, kind: 'custom' };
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
