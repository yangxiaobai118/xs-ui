import { describe, expect, it, vi } from 'vitest';

import { buildClonePayload, pickClonePort } from '@/lib/xray/inbound-clone';
import { DBInbound } from '@/models/dbinbound';
import { RandomUtil, Wireguard } from '@/utils';

function sourceInbound() {
  return new DBInbound({
    id: 7,
    port: 443,
    listen: '0.0.0.0',
    protocol: 'vless',
    remark: 'edge',
    enable: true,
    settings: JSON.stringify({
      clients: [{ id: 'uuid-1', email: 'a@test', flow: 'xtls-rprx-vision' }],
      decryption: 'none',
    }),
    streamSettings: {
      network: 'tcp',
      security: 'reality',
      realitySettings: { dest: 'www.lovelive-anime.jp:443' },
    },
    sniffing: { enabled: true },
    nodeId: 2,
    shareAddrStrategy: 'node',
    shareAddr: '',
  });
}

describe('buildClonePayload', () => {
  it('omits nodeId for a local-panel target so the row stays panel-local', () => {
    const payload = buildClonePayload(sourceInbound(), 23456, null);
    expect(payload).not.toHaveProperty('nodeId');
  });

  it('carries nodeId for a node target', () => {
    const payload = buildClonePayload(sourceInbound(), 23456, 5);
    expect(payload.nodeId).toBe(5);
  });

  it('stages the clone disabled with cleared clients, fresh port, and no tag', () => {
    const payload = buildClonePayload(sourceInbound(), 23456, 3);
    expect(payload.enable).toBe(false);
    expect(payload.port).toBe(23456);
    expect(payload.listen).toBe('');
    expect(payload).not.toHaveProperty('tag');
    expect(payload.remark).toBe('edge (clone)');

    const settings = JSON.parse(payload.settings);
    // Clients are dropped (emails are unique panel-wide, UUIDs must not
    // repeat across nodes) while the rest of the settings survive verbatim.
    expect(settings.clients).toEqual([]);
    expect(settings.decryption).toBe('none');
  });

  it('stringifies object-shaped streamSettings and sniffing from hydrated rows', () => {
    const payload = buildClonePayload(sourceInbound(), 23456, null);
    expect(JSON.parse(payload.streamSettings)).toEqual({
      network: 'tcp',
      security: 'reality',
      realitySettings: { dest: 'www.lovelive-anime.jp:443' },
    });
    expect(JSON.parse(payload.sniffing)).toEqual({ enabled: true });
  });

  it('survives malformed settings JSON with an empty client list fallback', () => {
    const broken = sourceInbound();
    broken.settings = '{not json';
    const payload = buildClonePayload(broken, 23456, null);
    const settings = JSON.parse(payload.settings);
    expect(settings.clients ?? []).toEqual([]);
  });
});

describe('buildClonePayload credential refresh', () => {
  it('generates a new WireGuard server key and drops the stored public key', () => {
    const spy = vi.spyOn(Wireguard, 'generateKeypair').mockReturnValue({
      publicKey: 'new-public',
      privateKey: 'new-private',
    });
    const source = sourceInbound();
    source.protocol = 'wireguard';
    source.settings = JSON.stringify({
      secretKey: 'old-private',
      publicKey: 'old-public',
      clients: [],
    });
    const settings = JSON.parse(buildClonePayload(source, 23456, null).settings);
    expect(settings.secretKey).toBe('new-private');
    expect(settings).not.toHaveProperty('publicKey');
    expect(settings.clients).toEqual([]);
    spy.mockRestore();
  });

  it('generates a new Shadowsocks password for the source method', () => {
    const spy = vi
      .spyOn(RandomUtil, 'randomShadowsocksPassword')
      .mockReturnValue('new-ss-password');
    const source = sourceInbound();
    source.protocol = 'shadowsocks';
    source.settings = JSON.stringify({
      method: '2022-blake3-aes-128-gcm',
      password: 'old',
      clients: [],
    });
    const settings = JSON.parse(buildClonePayload(source, 23456, null).settings);
    expect(settings.password).toBe('new-ss-password');
    expect(spy).toHaveBeenCalledWith('2022-blake3-aes-128-gcm');
    spy.mockRestore();
  });

  it('replaces HTTP and Mixed proxy accounts with fresh credentials', () => {
    const spy = vi
      .spyOn(RandomUtil, 'randomLowerAndNum')
      .mockReturnValueOnce('new-user')
      .mockReturnValueOnce('new-pass');
    const source = sourceInbound();
    source.protocol = 'mixed';
    source.settings = JSON.stringify({ accounts: [{ user: 'old-user', pass: 'old-pass' }] });
    const settings = JSON.parse(buildClonePayload(source, 23456, null).settings);
    expect(settings.accounts).toEqual([{ user: 'new-user', pass: 'new-pass' }]);
    spy.mockRestore();
  });

  it('regenerates REALITY shortIds as an array', () => {
    const spy = vi.spyOn(RandomUtil, 'randomShortIds').mockReturnValue('aa,bb');
    const source = sourceInbound();
    source.streamSettings = JSON.stringify({
      network: 'tcp',
      security: 'reality',
      realitySettings: { dest: 'www.lovelace.example:443', shortIds: ['old'] },
    });
    const stream = JSON.parse(buildClonePayload(source, 23456, null).streamSettings);
    expect(stream.realitySettings.shortIds).toEqual(['aa', 'bb']);
    expect(stream.realitySettings.dest).toBe('www.lovelace.example:443');
    spy.mockRestore();
  });

  it('refreshes AmneziaWG server keys and enabled obfuscation fields', () => {
    const keySpy = vi.spyOn(Wireguard, 'generateKeypair').mockReturnValue({
      publicKey: 'new-awg-public',
      privateKey: 'new-awg-private',
    });
    const randomSpy = vi.spyOn(Math, 'random').mockReturnValue(0.5);
    const source = sourceInbound();
    source.protocol = 'amneziawg';
    source.settings = JSON.stringify({
      server: {
        privateKey: 'old-private',
        publicKey: 'old-public',
        jc: 4,
        jmin: 10,
        jmax: 50,
        s1: 30,
        s2: 45,
        s3: 10,
        s4: 20,
        headerProtectionKey: 'old-hp',
        h1: '100',
        h2: '2',
        clients: [],
      },
    });
    const server = JSON.parse(buildClonePayload(source, 23456, null).settings).server;
    expect(server.privateKey).toBe('new-awg-private');
    expect(server.publicKey).toBe('new-awg-public');
    expect(server.jc).not.toBe(4);
    expect(server.headerProtectionKey).not.toBe('old-hp');
    expect(server.h2).toBe('2');
    keySpy.mockRestore();
    randomSpy.mockRestore();
  });
});

describe('pickClonePort', () => {
  it('never returns a port already bound on the target', () => {
    const used = new Set<number>();
    for (let p = 10000; p <= 60000; p++) if (p !== 23456) used.add(p);
    expect(pickClonePort(used)).toBe(23456);
  });

  it('stops probing when the range looks exhausted instead of spinning', () => {
    const used = new Set<number>();
    for (let p = 10000; p <= 60000; p++) used.add(p);
    const port = pickClonePort(used);
    expect(port).toBeGreaterThanOrEqual(10000);
    expect(port).toBeLessThanOrEqual(60000);
  });
});
