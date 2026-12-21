import { describe, expect, it } from 'vitest';
import { historyValueFormatter } from '@/lib/history-chart';

describe('historyValueFormatter', () => {
  it('formats network history in bytes by default', () => {
    const f = historyValueFormatter('B/s', 'netUp');
    expect(f(1_000_000)).toBe('976 KB/s');
  });

  it('formats network history in bits when selected', () => {
    const f = historyValueFormatter('B/s', 'netUp', 'bits');
    expect(f(1_000_000)).toBe('8 Mbit/s');
  });
});
