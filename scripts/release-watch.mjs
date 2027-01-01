#!/usr/bin/env node
// Wait for the workflows a release tag triggers and optionally post the result to a webhook.
//
// Usage:
//   GH_TOKEN=... node scripts/release-watch.mjs --tag vX.Y.Z [--repo owner/name]
//       [--require "Release XS-UI,Release XS-UI for Docker"] [--timeout-seconds 900] [--interval-seconds 15]
//       [--webhook URL]   (or RELEASE_NOTIFY_WEBHOOK)
import { execFileSync } from 'node:child_process';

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
    const url = execFileSync('git', ['remote', 'get-url', 'origin'], { encoding: 'utf8' }).trim();
    const match = /github\.com[:/]([^/]+\/[^/]+?)(?:\.git)?$/.exec(url);
    if (match) return match[1];
  } catch {
    // handled by the caller
  }
  return '';
}

const args = parseArgs(process.argv.slice(2));
const tag = args.tag ? String(args.tag) : '';
if (!tag) {
  console.error('release-watch: pass --tag vX.Y.Z');
  process.exit(1);
}
const repo = String(args.repo || process.env.GITHUB_REPOSITORY || repoFromRemote());
const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN || '';
if (!repo) {
  console.error('release-watch: use --repo owner/name or set GITHUB_REPOSITORY');
  process.exit(1);
}
const required = String(args.require || 'Release XS-UI,Release XS-UI for Docker')
  .split(',')
  .map((name) => name.trim())
  .filter(Boolean);
const timeoutSeconds = args['timeout-seconds'] === undefined ? 900 : Number(args['timeout-seconds']);
const intervalSeconds = args['interval-seconds'] === undefined ? 15 : Number(args['interval-seconds']);
const webhook = args.webhook || process.env.RELEASE_NOTIFY_WEBHOOK || '';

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
  if (!res.ok) throw new Error(`GET ${path}: HTTP ${res.status}`);
  return body;
}

async function tagCommitSha() {
  const ref = await api(`/repos/${repo}/git/ref/tags/${encodeURIComponent(tag)}`);
  if (ref.object.type === 'commit') return ref.object.sha;
  const annotated = await api(`/repos/${repo}/git/tags/${ref.object.sha}`);
  return annotated.object.sha;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function main() {
  const sha = await tagCommitSha();
  const deadline = Date.now() + timeoutSeconds * 1000;
  let runs = [];
  let missing = [];
  for (;;) {
    const data = await api(`/repos/${repo}/actions/runs?head_sha=${sha}&per_page=100`);
    runs = [];
    missing = [];
    for (const name of required) {
      const matches = (data.workflow_runs || [])
        .filter((run) => run.name === name)
        .sort((a, b) => String(b.created_at).localeCompare(String(a.created_at)));
      if (matches.length === 0) missing.push(name);
      else runs.push(matches[0]);
    }
    const pending = runs.filter((run) => run.status !== 'completed');
    if (missing.length === 0 && pending.length === 0) break;
    if (Date.now() >= deadline) {
      const details = [
        ...missing.map((name) => `${name}: not started`),
        ...pending.map((run) => `${run.name}: ${run.status}`),
      ].join('; ');
      console.error(`release-watch ${tag}: timed out (${details})`);
      await notify(`[${repo}] ${tag}: 发布工作流超时\n${details}`);
      process.exit(1);
    }
    await sleep(intervalSeconds * 1000);
  }

  const failed = runs.filter((run) => run.conclusion !== 'success');
  const lines = runs.map((run) => `${run.name}: ${run.conclusion} ${run.html_url}`);
  console.log(`release-watch ${tag} (${sha}):`);
  for (const line of lines) console.log(`  ${line}`);
  const message = `[${repo}] ${tag} 发布工作流完成\n${lines.join('\n')}\nhttps://github.com/${repo}/releases/tag/${tag}`;
  await notify(message);
  if (failed.length) process.exit(1);
}

async function notify(message) {
  if (!webhook) return;
  const res = await fetch(webhook, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text: message }),
  });
  if (!res.ok) console.error(`release-watch: webhook HTTP ${res.status}`);
}

main().catch((err) => {
  console.error(`release-watch: ${err.message}`);
  process.exit(1);
});
