import { describe, expect, it } from 'vitest';

import { detectLogTone, groupLogTones } from '@/pages/ops/logLevel';

// Fixtures are real lines from the three producers the Ops log viewer merges:
// nginx's error.log, journald's `xs-ui` unit, and the panel's in-memory app log.
describe('detectLogTone', () => {
  it('colors nginx bracket levels that the old space-delimited match missed', () => {
    expect(
      detectLogTone('2026/12/04 12:45:10 [emerg] 2643493#2643493: "user" directive is not allowed'),
    ).toBe('error');
    expect(
      detectLogTone(
        '2026/12/04 12:43:06 [warn] 2642200#2642200: the "listen ... http2" is deprecated',
      ),
    ).toBe('warn');
    expect(detectLogTone('2026/12/04 12:43:06 [notice] 1#1: signal process started')).toBe('info');
    expect(detectLogTone('2026/12/04 12:43:06 [debug] 1#1: accept event')).toBe('debug');
  });

  it('colors journald and app-log levels printed bare and upper-case', () => {
    expect(
      detectLogTone(
        'Dec 04 12:42:41 host /usr/local/xs-ui/xs-ui[2641753]: WARNING - XRAY: core: Xray 26.11.9 started',
      ),
    ).toBe('warn');
    expect(detectLogTone('2026/12/04 12:42:41 INFO - mtproto: started mtg')).toBe('info');
    expect(detectLogTone('2026/12/04 12:42:41 ERROR - xray: core exited')).toBe('error');
  });

  it('colors xray bracket levels and sing-box bare levels', () => {
    expect(detectLogTone('2026/12/04 12:42:41.123 [Info] app/proxyman: started')).toBe('info');
    expect(detectLogTone('+0800 2026-12-04T12:42:41+08:00 INFO inbound/vless: started')).toBe(
      'info',
    );
    expect(detectLogTone('+0800 2026-12-04T12:42:41+08:00 ERROR inbound: dial failed')).toBe(
      'error',
    );
  });

  it('uses the leftmost level so a quoted nginx sample cannot outrank the entry level', () => {
    expect(
      detectLogTone(
        'Dec 04 12:45:30 host xs-ui[1]: WARNING - save failed: nginx: [emerg] "user" directive is not allowed',
      ),
    ).toBe('warn');
  });

  it('leaves lines without a level token uncolored', () => {
    expect(
      detectLogTone('    nginx: configuration file /etc/nginx/nginx.conf test failed'),
    ).toBeNull();
    expect(detectLogTone('xray: no error reported by the health probe')).toBeNull();
  });
});

describe('groupLogTones', () => {
  it('keeps continuation lines in the tone of the entry they belong to', () => {
    const rows = groupLogTones([
      'Dec 04 12:45:30 host xs-ui[1]: WARNING - save failed',
      'nginx: configuration file /etc/nginx/nginx.conf test failed',
      'Dec 04 12:46:13 host xs-ui[1]: INFO - serving',
    ]);
    expect(rows.map((row) => row.tone)).toEqual(['warn', 'warn', 'info']);
  });

  it('does not color the first line when the buffer starts mid-entry', () => {
    expect(
      groupLogTones(['    nginx: configuration file /etc/nginx/nginx.conf test failed']),
    ).toEqual([
      { line: '    nginx: configuration file /etc/nginx/nginx.conf test failed', tone: null },
    ]);
  });
});
