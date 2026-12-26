import { fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { HostRecord } from '@/api/queries/useHostsQuery';
import HostFormModal from '@/pages/hosts/HostFormModal';
import type { InboundOption } from '@/schemas/client';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

const PINNED_HEX = '2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881';
const FETCHED_HEX = 'a'.repeat(64);
const FETCH_BUTTON = 'Fetch the hash by pinging the SNI (Xray tls ping)';

function hostWith(fields: Partial<HostRecord>): HostRecord {
  return {
    groupId: 'g1',
    remark: 'DE TLS',
    inboundIds: [1],
    security: 'tls',
    pinnedPeerCertSha256: [PINNED_HEX],
    ...fields,
  } as HostRecord;
}

function tlsInbound(overrides: Partial<InboundOption> = {}): InboundOption {
  return {
    id: 1,
    remark: 'in',
    tag: 'in',
    protocol: 'vless',
    network: 'tcp',
    security: 'tls',
    port: 2096,
    ...overrides,
  };
}

beforeEach(() => {
  vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', []) as never);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('Host form certificate pin fetch', () => {
  it('fetches the leaf certificate for a single TLS host and keeps existing pins', async () => {
    const post = vi.spyOn(HttpUtil, 'post').mockImplementation(async (url) => {
      if (url === '/panel/api/server/getRemoteCertHash') {
        return new Msg(true, '', [FETCHED_HEX]) as never;
      }
      return new Msg(true, '', {}) as never;
    });
    const save = vi.fn().mockResolvedValue({ success: true });
    const host = hostWith({
      hosts: ['edge.example.com'],
      port: 443,
      snis: ['dash.example.com'],
    });

    renderWithProviders(
      <HostFormModal
        open
        mode="edit"
        host={host}
        inboundOptions={[tlsInbound()]}
        existingHosts={[host]}
        save={save}
        onOpenChange={() => {}}
      />,
    );

    fireEvent.click(await screen.findByRole('tab', { name: /Security/ }));
    fireEvent.click(await screen.findByRole('button', { name: FETCH_BUTTON }));
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith(
        '/panel/api/server/getRemoteCertHash',
        { server: 'edge.example.com:443', sni: 'dash.example.com', allowPrivate: false },
        { silent: true },
      ),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save.mock.calls[0][0].pinnedPeerCertSha256).toEqual([PINNED_HEX, FETCHED_HEX]);
  });

  it('does not probe when the host has more than one address', async () => {
    const post = vi.spyOn(HttpUtil, 'post').mockResolvedValue(new Msg(true, '', {}) as never);
    const host = hostWith({
      hosts: ['a.example.com', 'b.example.com'],
      port: 443,
      snis: ['dash.example.com'],
    });

    renderWithProviders(
      <HostFormModal
        open
        mode="edit"
        host={host}
        inboundOptions={[tlsInbound()]}
        existingHosts={[host]}
        save={vi.fn()}
        onOpenChange={() => {}}
      />,
    );

    fireEvent.click(await screen.findByRole('tab', { name: /Security/ }));
    fireEvent.click(await screen.findByRole('button', { name: FETCH_BUTTON }));
    await waitFor(() =>
      expect(
        (screen.getByRole('button', { name: FETCH_BUTTON }) as HTMLButtonElement).disabled,
      ).toBe(false),
    );
    expect(post).not.toHaveBeenCalledWith(
      '/panel/api/server/getRemoteCertHash',
      expect.anything(),
      expect.anything(),
    );
  });
});
