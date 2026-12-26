import { describe, expect, it } from 'vitest';
import {
  delayedDaysFromExpiry,
  delayedExpiry,
  delayedDaysLabel,
} from '@/lib/clients/delayed-start';

describe('delayed-start helpers', () => {
  it('keeps fractional days and rounds to whole milliseconds', () => {
    expect(delayedExpiry(0.7)).toBe(-60_480_000);
    expect(delayedExpiry(0.25)).toBe(-21_600_000);
    expect(delayedExpiry(36 / 24)).toBe(-129_600_000);
    expect(delayedExpiry(0.000000001)).toBe(-1);
    expect(delayedExpiry(0)).toBe(0);
  });
  it('recovers fractional days without losing sub-millisecond precision', () => {
    expect(delayedDaysFromExpiry(-21_600_000)).toBe(0.25);
    expect(delayedDaysFromExpiry(-12_345_679)).toBe(0.1428898);
  });
  it('labels fractional and tiny periods', () => {
    expect(delayedDaysLabel(-6 * 3600_000)).toBe('0.25d');
    expect(delayedDaysLabel(-36 * 3600_000)).toBe('1.5d');
    expect(delayedDaysLabel(-600_000)).toBe('<0.01d');
  });
});
