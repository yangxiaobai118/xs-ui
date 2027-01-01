#!/usr/bin/env node
// Verify a published GitHub release: asset count, checksum companions and SHA-256 values.
//
// Usage:
//   GH_TOKEN=... node scripts/verify-release.mjs --tag vX.Y.Z [--repo owner/name] [--expect-assets 36]
//
// Every non-`.sha256` asset must have a `<name>.sha256` companion whose recorded hash matches
// the asset's GitHub digest (or a streaming SHA-256 computation when no digest is exposed).
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';

function parseArgs(argv) {
  const out = {};
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (!arg.startsWith('--')) continue;
    const eq = arg.indexOf('=');
    if (eq >= 0) {
      out[arg.slice(2, eq)] = arg.slice(eq + 1);
    } else {
      const next = argv[i + 1];
      if (next === undefined || next.startsWith('--')) out[arg.slice(2)] = true;
      else {
        out[arg.slice(2)] = next;
        i++;
      }
    }
  }
  return out;
}

function repoFromRemote() {
  try {
    const url = execFileSync('git', ['remote', 'get-url', 'origin'], {
      encoding: 'utf8',
    });
    const match = /github\.com[:/]([^/]+\/[^/]+?)(?:\.git)?$/.exec(url.trim());
    if (match) return match[1];
  } catch {
    // handled by the caller
  }
  return '';
}

const args = parseArgs(process.argv.slice(2));
const tag = args.tag ? String(args.tag) : '';
if (!tag) {
  console.error('verify-release: pass --tag vX.Y.Z');
  process.exit(1);
}
const repo = String(args.repo || process.env.GITHUB_REPOSITORY || repoFromRemote());
const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN || '';
if (!repo) {
  console.error('verify-release: use --repo owner/name or set GITHUB_REPOSITORY');
  process.exit(1);
}
const expectAssets = args['expect-assets'] === undefined ? 36 : Number(args['expect-assets']);

const headers = {
  Accept: 'application/vnd.github+json',
  'X-GitHub-Api-Version': '2022-11-28',
};
if (token) headers.Authorization = `Bearer ${token}`;

async function api(path) {
  const res = await fetch(`https://api.github.com${path}`, { headers });
  const text = await res.text();
  let body;
  try {
    body = JSON.parse(text);
  } catch {
    body = text;
  }
  if (!res.ok) {
    throw new Error(`GET ${path}: HTTP ${res.status} ${typeof body === 'string' ? body.slice(0, 200) : JSON.stringify(body).slice(0, 200)}`);
  }
  return body;
}

async function downloadAsset(asset) {
  const res = await fetch(`https://api.github.com/repos/${repo}/releases/assets/${asset.id}`, {
    headers: { ...headers, Accept: 'application/octet-stream' },
  });
  if (!res.ok) throw new Error(`download ${asset.name}: HTTP ${res.status}`);
  return res;
}

function sha256(stream) {
  return new Promise((resolve, reject) => {
    const hash = createHash('sha256');
    stream.on('data', (chunk) => hash.update(chunk));
    stream.on('error', reject);
    stream.on('end', () => resolve(hash.digest('hex')));
  });
}

async function main() {
  const release = await api(`/repos/${repo}/releases/tags/${encodeURIComponent(tag)}`);
  const assets = [];
  for (let page = 1; ; page++) {
    const batch = await api(`/repos/${repo}/releases/${release.id}/assets?per_page=100&page=${page}`);
    assets.push(...batch);
    if (batch.length < 100) break;
  }

  const errors = [];
  if (Number.isFinite(expectAssets) && assets.length !== expectAssets) {
    errors.push(`asset count ${assets.length}, expected ${expectAssets}`);
  }
  const byName = new Map(assets.map((asset) => [asset.name, asset]));
  for (const asset of assets) {
    if (!asset.name.endsWith('.sha256')) continue;
    const target = asset.name.slice(0, -'.sha256'.length);
    if (!byName.has(target)) errors.push(`checksum ${asset.name} has no matching asset ${target}`);
  }
  let verified = 0;
  for (const asset of assets) {
    if (asset.name.endsWith('.sha256')) continue;
    const shaAsset = byName.get(asset.name + '.sha256');
    if (!shaAsset) {
      errors.push(`missing checksum asset for ${asset.name}`);
      continue;
    }
    const text = await (await downloadAsset(shaAsset)).text();
    const match = /^([0-9a-fA-F]{64})\s+\*?(.+)?\s*$/.exec(text.trim().split('\n')[0] || '');
    if (!match) {
      errors.push(`${shaAsset.name}: unreadable checksum "${text.trim().slice(0, 80)}"`);
      continue;
    }
    const want = match[1].toLowerCase();
    if (match[2] && match[2].trim() !== asset.name) {
      errors.push(`${shaAsset.name}: names ${match[2].trim()}, expected ${asset.name}`);
    }
    let got = '';
    if (asset.digest && asset.digest.startsWith('sha256:')) {
      got = asset.digest.slice('sha256:'.length).toLowerCase();
    } else {
      got = await sha256((await downloadAsset(asset)).body);
    }
    if (got !== want) {
      errors.push(`${asset.name}: sha256 ${got}, checksum file says ${want}`);
      continue;
    }
    verified++;
  }

  if (errors.length) {
    console.error(`verify-release ${tag}: ${errors.length} problem(s)`);
    for (const err of errors) console.error(`  - ${err}`);
    process.exit(1);
  }
  console.log(`verify-release ${tag}: OK, ${assets.length} assets, ${verified} checksums verified`);
  console.log(release.html_url);
}

main().catch((err) => {
  console.error(`verify-release: ${err.message}`);
  process.exit(1);
});
