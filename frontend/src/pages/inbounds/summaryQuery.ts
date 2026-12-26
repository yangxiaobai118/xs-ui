import { useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { z } from 'zod';

import { keys } from '@/api/queryKeys';
import { getSharedWebSocketClient } from '@/api/websocket';
import { InboundSummaryRowSchema } from '@/generated/zod';
import { DBInbound } from '@/models/dbinbound';
import { HttpUtil } from '@/utils';

const inboundSummarySchema = z.array(InboundSummaryRowSchema);

export function summaryToInbound(row: z.infer<typeof InboundSummaryRowSchema>) {
  return new DBInbound({
    ...row,
    settings: { network: row.network, allowedNetwork: row.network, udp: row.udpSupported },
    streamSettings: { network: row.network, security: row.security },
  });
}

export function useInboundSummary(enabled: boolean) {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!enabled) return;
    const client = getSharedWebSocketClient();
    const refresh = () => {
      void queryClient.invalidateQueries({ queryKey: keys.inbounds.summary() });
    };
    const onInvalidate = (payload: unknown) => {
      const type = (payload as { type?: string } | null)?.type;
      if (type === 'inbounds' || type === 'clients') refresh();
    };
    const onTraffic = (payload: unknown) => {
      if (payload && typeof payload === 'object' && 'onlineByGuid' in payload) refresh();
    };
    const onStats = (payload: unknown) => {
      const delta = payload as { clients?: unknown; inbounds?: unknown } | null;
      if (
        [delta?.clients, delta?.inbounds].some((rows) => Array.isArray(rows) && rows.length > 0)
      ) {
        refresh();
      }
    };
    const listeners: [string, (payload: unknown) => void][] = [
      ['invalidate', onInvalidate],
      ['inbounds', refresh],
      ['traffic', onTraffic],
      ['client_stats', onStats],
      ['connected', refresh],
      ['disconnected', refresh],
    ];
    for (const [event, handler] of listeners) client.on(event, handler);
    return () => {
      for (const [event, handler] of listeners) client.off(event, handler);
    };
  }, [enabled, queryClient]);

  return useQuery({
    queryKey: keys.inbounds.summary(),
    enabled,
    queryFn: async ({ signal }) => {
      const msg = await HttpUtil.get('/panel/api/inbounds/summary', undefined, {
        silent: true,
        signal,
      });
      if (!msg?.success) throw new Error(msg?.msg || 'Failed to fetch inbound summary');
      return inboundSummarySchema.parse(msg.obj);
    },
    staleTime: 10_000,
    refetchInterval: 30_000,
    refetchOnWindowFocus: true,
    refetchOnReconnect: true,
    retry: false,
  });
}
