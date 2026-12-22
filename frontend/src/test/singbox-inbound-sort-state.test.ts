import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  readSingboxInboundSort,
  writeSingboxInboundSort,
} from '@/pages/singbox/inboundSortState';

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

describe('sing-box inbound sort state', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('round-trips a valid sort and clears it', () => {
    vi.stubGlobal('localStorage', memoryStorage());
    writeSingboxInboundSort({ columnKey: 'clientCount', order: 'ascend' });
    expect(readSingboxInboundSort()).toEqual({ columnKey: 'clientCount', order: 'ascend' });
    writeSingboxInboundSort(null);
    expect(readSingboxInboundSort()).toBeNull();
  });

  it('ignores malformed saved values', () => {
    const storage = memoryStorage();
    vi.stubGlobal('localStorage', storage);
    storage.setItem('singboxInboundsSortState', '{"columnKey":"","order":"ascend"}');
    expect(readSingboxInboundSort()).toBeNull();
    storage.setItem('singboxInboundsSortState', 'not json');
    expect(readSingboxInboundSort()).toBeNull();
  });
});
