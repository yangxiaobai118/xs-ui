import { afterEach, describe, expect, it, vi } from 'vitest';
import { readInboundSort, writeInboundSort } from '@/pages/inbounds/list/sortState';

function memoryStorage(): Storage {
  const data = new Map<string, string>();
  return {
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => void data.set(key, String(value)),
    removeItem: (key) => void data.delete(key),
    clear: () => data.clear(),
    key: (index) => [...data.keys()][index] ?? null,
    length: data.size,
  };
}

describe('inbound sort state', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('round-trips a valid sort and clears it', () => {
    vi.stubGlobal('localStorage', memoryStorage());
    expect(readInboundSort()).toBeNull();
    writeInboundSort({ columnKey: 'port', order: 'descend' });
    expect(readInboundSort()).toEqual({ columnKey: 'port', order: 'descend' });
    writeInboundSort(null);
    expect(readInboundSort()).toBeNull();
  });

  it('ignores malformed or unsafe saved values', () => {
    const storage = memoryStorage();
    vi.stubGlobal('localStorage', storage);
    storage.setItem('inboundsSortState', '{"columnKey":"","order":"ascend"}');
    expect(readInboundSort()).toBeNull();
    storage.setItem('inboundsSortState', '{"columnKey":"port","order":"bad"}');
    expect(readInboundSort()).toBeNull();
    storage.setItem('inboundsSortState', 'not json');
    expect(readInboundSort()).toBeNull();
  });
});
