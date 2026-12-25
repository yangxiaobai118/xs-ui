import { RandomUtil, Wireguard } from '@/utils';
import {
  awgClientVersion,
  generateAwgObfuscation,
  handshakesOffTransportGrid,
  type AwgObfuscation,
} from '@/lib/xray/amneziawg-obfuscation';
import { createDefaultInboundSettings } from '@/lib/xray/inbound-defaults';
import { coerceInboundJsonField, type DBInbound } from '@/models/dbinbound';


type JsonRecord = Record<string, unknown>;

function isRecord(value: unknown): value is JsonRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

const isOn = (value: unknown) => Number(value) > 0;

function isCustomHeader(value: unknown, n: number): boolean {
  const header = String(value ?? '').replace(/\s/g, '');
  if (header === '') return false;
  const bounds = header.split('-');
  return bounds.length > 2 || !bounds.every((b) => /^\d+$/.test(b) && Number(b) === n);
}

const AWG_HEADERS = ['h1', 'h2', 'h3', 'h4'] as const;

function renewAmneziawgObfuscation(server: JsonRecord, generated: AwgObfuscation): JsonRecord {
  const fresh: JsonRecord = { ...server, ...Wireguard.generateKeypair() };
  const renew = (...fields: (keyof AwgObfuscation)[]) => {
    for (const field of fields) fresh[field] = generated[field];
  };
  if (isOn(server.jc)) renew('jc', 'jmin', 'jmax');
  if (isOn(server.s1)) renew('s1');
  if (isOn(server.s2)) renew('s2');
  if ((Number(fresh.s1) || 0) + 56 === Number(fresh.s2)) {
    fresh.s1 = server.s1;
    fresh.s2 = server.s2;
  }
  if (isOn(server.s3)) renew('s3');
  if (isOn(server.s4)) renew('s4');
  if (server.headerProtectionKey) renew('headerProtectionKey');
  AWG_HEADERS.forEach((h, i) => {
    if (isCustomHeader(server[h], i + 1)) renew(h);
  });
  return fresh;
}

function freshAmneziawgServer(server: JsonRecord): JsonRecord {
  const version = awgClientVersion(server);
  let fresh = renewAmneziawgObfuscation(server, generateAwgObfuscation(version));
  const renewed = (['s1', 's2', 's3'] as const).filter((s) => isOn(server[s]));
  for (let draws = 1; version === '2.0' && draws < 64; draws++) {
    if (handshakesOffTransportGrid(fresh, renewed)) break;
    fresh = renewAmneziawgObfuscation(server, generateAwgObfuscation(version));
  }
  return fresh;
}

function freshProxyAccount() {
  return { user: RandomUtil.randomLowerAndNum(8), pass: RandomUtil.randomLowerAndNum(12) };
}

// The clone has no clients yet, so no one can depend on these inbound-level secrets.
function withFreshCredentials(protocol: string, settings: JsonRecord): JsonRecord {
  switch (protocol) {
    case 'wireguard': {
      const { publicKey: _publicKey, pubKey: _pubKey, ...rest } = settings;
      return { ...rest, secretKey: Wireguard.generateKeypair().privateKey };
    }
    case 'amneziawg':
      if (!isRecord(settings.server)) return settings;
      return { ...settings, server: freshAmneziawgServer(settings.server) };
    case 'shadowsocks': {
      const method = typeof settings.method === 'string' ? settings.method : undefined;
      return { ...settings, password: RandomUtil.randomShadowsocksPassword(method) };
    }
    case 'http':
    case 'mixed':
      if (!Array.isArray(settings.accounts)) return settings;
      return { ...settings, accounts: settings.accounts.map(() => freshProxyAccount()) };
    default:
      return settings;
  }
}

function cloneStreamSettings(value: unknown): string {
  const stream = coerceInboundJsonField(value);
  const reality = stream.realitySettings;
  if (isRecord(reality) && Array.isArray(reality.shortIds)) {
    const shortIds = RandomUtil.randomShortIds()
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    return JSON.stringify({ ...stream, realitySettings: { ...reality, shortIds } });
  }
  return typeof value === 'string' ? value : JSON.stringify(value ?? {});
}

/*
 * Payload for POST /panel/api/inbounds/add reproducing `dbInbound` as a
 * staged copy: fresh port, empty client list (emails are unique panel-wide
 * and UUIDs must not repeat across nodes), disabled, no tag (the backend
 * regenerates one with the correct per-node prefix), cleared listen (listen
 * addresses are node-local). `nodeId === null` targets the local panel; the
 * field is omitted from the wire payload then, matching the add-form adapter.
 */
export function buildClonePayload(dbInbound: DBInbound, port: number, nodeId: number | null) {
  let raw: JsonRecord = {};
  try {
    raw = { ...coerceInboundJsonField(dbInbound.settings) };
  } catch {
    const fallback = createDefaultInboundSettings(dbInbound.protocol);
    raw = fallback ? { ...(fallback as JsonRecord) } : {};
  }
  raw.clients = [];
  const clonedSettings = JSON.stringify(withFreshCredentials(dbInbound.protocol, raw));
  const streamSettingsString = cloneStreamSettings(dbInbound.streamSettings);
  const sniffingString =
    typeof dbInbound.sniffing === 'string'
      ? dbInbound.sniffing
      : JSON.stringify(dbInbound.sniffing ?? {});
  return {
    up: 0,
    down: 0,
    total: 0,
    remark: `${dbInbound.remark} (clone)`,
    enable: false,
    expiryTime: 0,
    listen: '',
    port,
    protocol: dbInbound.protocol,
    settings: clonedSettings,
    streamSettings: streamSettingsString,
    sniffing: sniffingString,
    shareAddrStrategy: dbInbound.shareAddrStrategy,
    shareAddr: dbInbound.shareAddr,
    ...(nodeId != null ? { nodeId } : {}),
  };
}

/*
 * Random clone port in the add-form's range, avoiding ports already bound on
 * the target node (client-side pre-check; the backend's node-scoped conflict
 * check stays the final arbiter). A few random tries cover the common sparse
 * case; a target so dense that those all miss falls back to a deterministic
 * scan so a free port is always found when one exists.
 */
export function pickClonePort(used: Set<number> | undefined): number {
  let port = RandomUtil.randomInteger(10000, 60000);
  if (!used) return port;
  for (let attempts = 0; attempts < 20 && used.has(port); attempts++) {
    port = RandomUtil.randomInteger(10000, 60000);
  }
  if (used.has(port)) {
    for (port = 10000; port <= 60000 && used.has(port); port++) {
      /* dense-range scan */
    }
    if (port > 60000) port = RandomUtil.randomInteger(10000, 60000);
  }
  return port;
}
