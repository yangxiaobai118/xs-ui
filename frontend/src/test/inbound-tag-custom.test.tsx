import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import InboundFormModal from '@/pages/inbounds/form/InboundFormModal';
import { DBInbound } from '@/models/dbinbound';
import { HttpUtil, Msg } from '@/utils';

import { renderWithProviders } from './test-utils';

const post = vi.mocked(HttpUtil.post);

function primaryButton(): HTMLButtonElement {
  const button = document.querySelector('.ant-modal-footer .ant-btn-primary');
  if (!button) throw new Error('Primary modal button not found');
  return button as HTMLButtonElement;
}

function editableVlessInbound(overrides: Partial<Record<string, unknown>> = {}) {
  return new DBInbound({
    id: 42,
    port: 41234,
    listen: '',
    protocol: 'vless',
    remark: 'edge vless',
    tag: 'in-41234-tcp',
    enable: true,
    settings: {
      clients: [
        {
          id: '11111111-1111-4111-8111-111111111111',
          email: 'stored@example.test',
          enable: true,
        },
      ],
      decryption: 'none',
      encryption: 'none',
      fallbacks: [],
    },
    streamSettings: {
      network: 'tcp',
      security: 'none',
      tcpSettings: { header: { type: 'none' } },
    },
    sniffing: { enabled: false },
    nodeId: null,
    shareAddrStrategy: 'listen',
    shareAddr: '',
    ...overrides,
  });
}

beforeEach(() => {
  post.mockReset();
});

async function openEditor(inbound: DBInbound) {
  const onSaved = vi.fn();
  post.mockImplementation(async (url) =>
    url === '/panel/api/inbounds/checkTag'
      ? new Msg(true, '', {
          unchanged: false,
          valid: true,
          reason: '',
          routingRefs: 0,
          loopbackRefs: 0,
        })
      : new Msg(true, 'ok', { id: inbound.id }),
  );
  renderWithProviders(
    <InboundFormModal
      open
      mode="edit"
      dbInbound={inbound}
      dbInbounds={[inbound]}
      availableNodes={[]}
      onClose={() => {}}
      onSaved={onSaved}
    />,
  );
  await act(async () => {});
  return {
    tagInput: screen.getByLabelText('Inbound ID (tag)') as HTMLInputElement,
    save: async () => {
      fireEvent.click(primaryButton());
      await waitFor(() => expect(onSaved).toHaveBeenCalledTimes(1));
      const update = post.mock.calls.find(([url]) => url.includes('/inbounds/update/'));
      return update?.[1] as { tag: string; port: number };
    },
  };
}

describe('custom inbound tag', () => {
  it('opens with the stored custom ID and saves it unchanged', async () => {
    const { tagInput, save } = await openEditor(editableVlessInbound({ tag: 'my-custom-tag' }));
    expect(tagInput.value).toBe('my-custom-tag');
    expect((await save()).tag).toBe('my-custom-tag');
  });

  it('keeps a custom ID that was cleared and pasted back when the port changes', async () => {
    const { tagInput, save } = await openEditor(editableVlessInbound({ tag: 'my-custom-tag' }));
    fireEvent.change(tagInput, { target: { value: '' } });
    fireEvent.change(tagInput, { target: { value: 'my-custom-tag' } });
    fireEvent.change(screen.getByLabelText('Port'), { target: { value: '45678' } });
    expect(await save()).toMatchObject({ port: 45678, tag: 'my-custom-tag' });
  });

  it('generates the ID of a MASQUE inbound from its ALPN', async () => {
    const { tagInput, save } = await openEditor(
      editableVlessInbound({
        protocol: 'masque',
        settings: { clients: [], address: ['10.14.0.1/24'] },
        streamSettings: {
          network: 'masque',
          security: 'tls',
          masqueSettings: { path: '/masque' },
          tlsSettings: {
            serverName: 'masque.example.test',
            alpn: ['h2'],
            certificates: [{ certificateFile: '/c.pem', keyFile: '/k.pem' }],
          },
        },
      }),
    );
    expect(tagInput.value).toBe('in-41234-tcp');
    fireEvent.change(screen.getByLabelText('Port'), { target: { value: '45678' } });
    expect(await save()).toMatchObject({ port: 45678, tag: 'in-45678-tcp' });
  });
});
