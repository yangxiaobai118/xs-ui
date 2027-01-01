#!/usr/bin/env node
// Generate release notes for a tag range from git history.
//
// Usage:
//   node scripts/release-notes.mjs [--from TAG] [--to TAG|HEAD] [--repo owner/name] [--output FILE]
//
// Without --from the previous tag reachable from --to is used. Entries are grouped by
// conventional commit type; the Full Changelog link is derived from --repo (or the
// origin remote / GITHUB_REPOSITORY).
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';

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

function git(args) {
  return execFileSync('git', args, { encoding: 'utf8' });
}

function repoFromRemote() {
  try {
    const url = git(['remote', 'get-url', 'origin']).trim();
    const match = /github\.com[:/]([^/]+\/[^/]+?)(?:\.git)?$/.exec(url);
    if (match) return match[1];
  } catch {
    // fall through to the error below
  }
  return '';
}

const args = parseArgs(process.argv.slice(2));
const repo = String(args.repo || process.env.GITHUB_REPOSITORY || repoFromRemote());
if (!repo) {
  console.error('release-notes: use --repo owner/name or set GITHUB_REPOSITORY');
  process.exit(1);
}
const to = String(args.to || 'HEAD');
let from = args.from ? String(args.from) : '';
if (!from) {
  try {
    from = git(['describe', '--tags', '--abbrev=0', `${to}^`]).trim();
  } catch {
    console.error(`release-notes: no tag found before ${to}; pass --from TAG`);
    process.exit(1);
  }
}

const log = git(['log', '--no-merges', '--format=%H%x09%s', `${from}..${to}`]);
const groups = { feat: [], fix: [], other: [] };
const conventional = /^([a-zA-Z]+)(?:\([^)]*\))?!?:\s+(.*)$/;
for (const line of log.split('\n')) {
  if (!line.trim()) continue;
  const tab = line.indexOf('\t');
  if (tab < 0) continue;
  const subject = line.slice(tab + 1).trim();
  if (/^chore\(release\):/i.test(subject) || /^v\d+\.\d+\.\d+$/.test(subject)) continue;
  const match = conventional.exec(subject);
  const type = match ? match[1].toLowerCase() : '';
  const text = match ? match[2] : subject;
  const bucket = type === 'feat' ? 'feat' : type === 'fix' ? 'fix' : 'other';
  groups[bucket].push(`- ${text}`);
}

const sections = [];
if (groups.feat.length) sections.push(`### 新功能\n\n${groups.feat.join('\n')}`);
if (groups.fix.length) sections.push(`### 修复\n\n${groups.fix.join('\n')}`);
if (groups.other.length) sections.push(`### 其他\n\n${groups.other.join('\n')}`);
const compare = `https://github.com/${repo}/compare/${from}...${to}`;
const notes = `## 更新内容\n\n${sections.join('\n\n')}\n\n**Full Changelog**: ${compare}\n`;

if (args.output) {
  writeFileSync(String(args.output), notes);
  console.error(`release-notes: wrote ${args.output} (${from}..${to}, ${Object.values(groups).flat().length} entries)`);
} else {
  process.stdout.write(notes);
}
