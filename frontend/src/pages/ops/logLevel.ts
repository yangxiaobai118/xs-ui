// Log lines reach the Ops viewer from nginx, journald and the cores; each source
// prints its level differently, so one classifier keeps colors and filters in sync.
export type OpsLogTone = 'error' | 'warn' | 'info' | 'debug';

const TONES: Record<string, OpsLogTone> = {
  emerg: 'error',
  alert: 'error',
  crit: 'error',
  critical: 'error',
  fatal: 'error',
  panic: 'error',
  err: 'error',
  error: 'error',
  warn: 'warn',
  warning: 'warn',
  notice: 'info',
  info: 'info',
  debug: 'debug',
  trace: 'debug',
  verbose: 'debug',
};

// nginx and xray bracket the level ([emerg], [warn], [Info]); journald, sing-box
// and the panel's app log print it bare and upper-case.
const BRACKETED =
  /\[(emerg|alert|crit|critical|fatal|panic|err|error|warn|warning|notice|info|debug|trace|verbose)\]/i;
const BARE =
  /\b(EMERG|ALERT|CRIT|CRITICAL|FATAL|PANIC|ERR|ERROR|WARN|WARNING|NOTICE|INFO|DEBUG|TRACE|VERBOSE)\b/;

const ANSI_COLOR = new RegExp(String.fromCharCode(27) + '\\[[0-9;]*m', 'g');

export function detectLogTone(line: string): OpsLogTone | null {
  const clean = line.replace(ANSI_COLOR, '');
  const bracketed = BRACKETED.exec(clean);
  const bare = BARE.exec(clean);
  const first = !bracketed
    ? bare
    : !bare
      ? bracketed
      : bracketed.index <= bare.index
        ? bracketed
        : bare;
  return first ? (TONES[first[1].toLowerCase()] ?? null) : null;
}

export interface OpsLogRow {
  line: string;
  tone: OpsLogTone | null;
}

// Journald keeps multi-line entries: only the first line carries the level, so a
// continuation line keeps the tone of the entry it belongs to.
export function groupLogTones(lines: string[]): OpsLogRow[] {
  let last: OpsLogTone | null = null;
  return lines.map((line) => {
    const found = detectLogTone(line);
    if (found) last = found;
    return { line, tone: found ?? last };
  });
}
