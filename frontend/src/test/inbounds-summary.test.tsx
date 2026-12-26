import type { ReactNode } from 'react';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';

import { keys } from '@/api/queryKeys';
import { useInbounds } from '@/pages/inbounds/useInbounds';

import { makeTestQueryClient } from './test-utils';

function seedSummary() {
  const rows = [1, 2].map((id) => ({
    id,
    protocol: 'vless',
    tag: `in-${id}`,
    enable: true,
    remark: `inbound-${id}`,
    port: 4400 + id,
    listen: '',
    up: 10,
    down: 20,
    total: 0,
    expiryTime: 0,
    counts: { total: 3, active: 2, disabled: 1, depleted: 0, expiring: 1 },
    online: id === 1 ? 1 : null,
    onlineAttribution: 'inbound',
    network: 'tcp',
    security: 'none',
    udpSupported: false,
  }));
  const queryClient = makeTestQueryClient();
  queryClient.setQueryData(keys.inbounds.summary(), rows);
  queryClient.setQueryData(keys.settings.defaults(), {});
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { rows, wrapper };
}

describe('inbound summary mode', () => {
  it('builds list rows and client counts from the summary endpoint', async () => {
    const { rows, wrapper } = seedSummary();
    const hook = renderHook(() => useInbounds(true), { wrapper });

    await waitFor(() => expect(hook.result.current.dbInbounds).toHaveLength(rows.length));
    expect(hook.result.current.fetchError).toBe('');
    expect(hook.result.current.dbInbounds.map((row) => row.tag)).toEqual(['in-1', 'in-2']);
    expect(hook.result.current.clientCount[1].summary).toEqual(rows[0].counts);
    expect(hook.result.current.clientCount[1].onlineTotal).toBe(1);
    expect(hook.result.current.clientCount[2].onlineTotal).toBeNull();
  });
});
