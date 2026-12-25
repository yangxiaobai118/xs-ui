import { describe, expect, it } from 'vitest';
import { sanitizeSupportUrl } from '@/pages/sub/supportUrl';

describe('sanitizeSupportUrl', () => {
  it('accepts http, https, mailto and tel links', () => {
    expect(sanitizeSupportUrl('https://example.com/help')).toBe('https://example.com/help');
    expect(sanitizeSupportUrl('mailto:support@example.com')).toBe('mailto:support@example.com');
    expect(sanitizeSupportUrl('tel:+10000000000')).toBe('tel:+10000000000');
  });
  it('rejects script and unsafe schemes', () => {
    expect(sanitizeSupportUrl('javascript:alert(1)')).toBe('');
    expect(sanitizeSupportUrl('data:text/html,test')).toBe('');
    expect(sanitizeSupportUrl('file:///etc/passwd')).toBe('');
    expect(sanitizeSupportUrl('https://example.com/\nfoo')).toBe('');
  });
  it('rejects empty and malformed values', () => {
    expect(sanitizeSupportUrl('')).toBe('');
    expect(sanitizeSupportUrl('not a url')).toBe('');
    expect(sanitizeSupportUrl('https://')).toBe('');
  });
});
