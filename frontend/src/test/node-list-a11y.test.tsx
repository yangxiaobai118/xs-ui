import '@testing-library/jest-dom/vitest';
import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import NodeList from '@/pages/nodes/NodeList';
import type { NodeRecord } from '@/schemas/node';

import { renderWithProviders } from './test-utils';

const noop = () => {};

const failing: NodeRecord = {
  id: 1,
  name: 'edge',
  guid: 'e1',
  transitive: false,
  enable: true,
  status: 'offline',
  lastError: 'dial tcp 10.0.0.2:2053: i/o timeout',
};

const online: NodeRecord = { ...failing, status: 'online', lastError: '' };

function renderList(node: NodeRecord = failing, isMobile = false) {
  renderWithProviders(
    <NodeList
      nodes={[node]}
      isMobile={isMobile}
      selectedIds={[]}
      onSelectionChange={noop}
      onAdd={noop}
      onMtls={noop}
      onEdit={noop}
      onDelete={noop}
      onProbe={noop}
      onToggleEnable={noop}
      onUpdateNode={noop}
      onUpdateSelected={noop}
      onRestart={noop}
    />,
  );
}

// The error lived only in a hover tooltip and the enable switch had no name, so a
// screen reader heard "exclamation-circle" and "switch" (s-ui#1293).
describe('NodeList screen-reader names', () => {
  it('announces the node error from the status column', () => {
    renderList();

    expect(screen.getByRole('button', { name: 'Offline' })).toHaveAccessibleDescription(
      `${failing.lastError} Configuration Unknown Node offline.`,
    );
  });

  it.each([false, true])('names the enable switch (mobile=%s)', (isMobile) => {
    renderList(failing, isMobile);

    expect(screen.getByRole('switch', { name: 'Enabled' }).getAttribute('aria-checked')).toBe(
      'true',
    );
  });
});

describe('NodeList client delete protocol', () => {
  it('labels a node that advertises bound-client-delete', () => {
    renderList({
      ...online,
      nodeCaps: ['bound-client-delete-v1'],
      supportsBoundClientDelete: true,
    });

    expect(screen.getByText('Bound')).toBeInTheDocument();
  });

  it('labels an online node without the capability as legacy fallback', () => {
    renderList({ ...online, nodeCaps: ['zstd'], supportsBoundClientDelete: false });

    expect(screen.getByText('Legacy fallback')).toBeInTheDocument();
  });
});

describe('NodeList configuration status tooltip', () => {
  it.each([
    {
      name: 'pending master sync',
      node: { ...online, configDirty: true },
      button: 'Online',
      tooltip: 'Config sync pending',
    },
    {
      name: 'paused disabled node',
      node: { ...online, enable: false, configDirty: true },
      button: 'Disabled',
      tooltip: 'Config sync paused',
    },
    {
      name: 'running core refusing a candidate',
      node: {
        ...online,
        xrayState: 'running',
        xrayError: 'config refused: address already in use',
        configDirty: true,
      },
      button: 'Online (Xray Error)',
      tooltip: 'Xray report',
    },
    {
      name: 'clear master queue',
      node: { ...online, configDirty: false, xrayState: 'running' },
      button: 'Online',
      tooltip: 'Master sync clear',
    },
  ])('shows $name in the status tooltip', async ({ node, button, tooltip }) => {
    renderList(node);

    const status = screen.getByRole('button', { name: button });
    fireEvent.focus(status);

    expect(await screen.findByRole('tooltip')).toHaveTextContent(tooltip);
  });

  it('keeps the refused configuration reason alongside pending sync', async () => {
    renderList({
      ...online,
      xrayState: 'running',
      xrayError: 'config refused: address already in use',
      configDirty: true,
    });

    fireEvent.focus(screen.getByRole('button', { name: 'Online (Xray Error)' }));

    const tooltip = await screen.findByRole('tooltip');
    expect(tooltip).toHaveTextContent('config refused: address already in use');
    expect(tooltip).toHaveTextContent('Configuration is waiting to sync.');
  });
});
