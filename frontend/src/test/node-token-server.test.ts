import { describe, expect, it } from 'vitest';
import { provesSameServer, type NodeServer } from '@/schemas/node';

const base: NodeServer = {
  scheme: 'https',
  address: 'node.example.test',
  port: 2053,
  tlsVerifyMode: 'verify',
  pinnedCertSha256: '',
};

describe('provesSameServer', () => {
  it('keeps the token only for the same host, port and scheme', () => {
    expect(provesSameServer(base, { ...base, address: ' NODE.example.test ' })).toBe(true);
    expect(provesSameServer(base, { ...base, port: 2054 })).toBe(false);
    expect(provesSameServer(base, { ...base, scheme: 'http' })).toBe(false);
    expect(provesSameServer(base, { ...base, tlsVerifyMode: 'skip' })).toBe(false);
  });

  it('recognises the same pinned certificate written as hex or base64', () => {
    const pinned: NodeServer = {
      ...base,
      tlsVerifyMode: 'pin',
      pinnedCertSha256: 'ab'.repeat(32),
    };
    const base64Pin = btoa(String.fromCharCode(...Array.from({ length: 32 }, () => 0xab)));
    expect(provesSameServer(pinned, { ...pinned, pinnedCertSha256: base64Pin })).toBe(true);
    expect(provesSameServer(pinned, { ...pinned, pinnedCertSha256: 'cd'.repeat(32) })).toBe(false);
    expect(provesSameServer(pinned, { ...pinned, tlsVerifyMode: 'verify' })).toBe(true);
  });
});
