import '@testing-library/jest-dom/vitest';
import { useState } from 'react';
import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import RoutingTab from '@/pages/xray/routing/RoutingTab';
import type { XraySettingsValue } from '@/hooks/useXraySetting';
import { renderWithProviders } from './test-utils';

vi.mock('@/components/feedback/PromptModal', () => ({
  default: ({
    open,
    onConfirm,
  }: {
    open: boolean;
    onConfirm: (value: string) => void;
  }) =>
    open ? (
      <button
        type="button"
        onClick={() =>
          onConfirm(
            JSON.stringify({
              rules: [
                { type: 'field', outboundTag: 'new1' },
                { type: 'field', outboundTag: 'new2' },
                { type: 'field', inboundTag: ['api'], outboundTag: 'api' },
                { type: 'field', ruleTag: 'xsui-dns-allow', outboundTag: 'direct' },
              ],
            }),
          )
        }
      >
        submit-import
      </button>
    ) : null,
}));

const initial = {
  routing: {
    rules: [
      { type: 'field', inboundTag: ['api'], outboundTag: 'api', enabled: true },
      { type: 'field', outboundTag: 'old', enabled: true },
      {
        type: 'field',
        ruleTag: 'xsui-dns-allow',
        ip: ['1.1.1.1'],
        port: '53',
        outboundTag: 'direct',
        enabled: true,
      },
      { type: 'field', inboundTag: ['_bl_b'], balancerTag: 'b', enabled: true },
    ],
  },
} as unknown as XraySettingsValue;

function Harness() {
  const [settings, setSettings] = useState<XraySettingsValue | null>(initial);
  return (
    <>
      <RoutingTab
        templateSettings={settings}
        setTemplateSettings={setSettings}
        inboundTags={[]}
        clientReverseTags={[]}
        isMobile={false}
      />
      <output data-testid="settings">{JSON.stringify(settings)}</output>
    </>
  );
}

function ruleDestinations() {
  const settings = JSON.parse(
    screen.getByTestId('settings').textContent || '{}',
  ) as XraySettingsValue;
  return settings.routing?.rules?.map((rule) => rule.outboundTag || rule.balancerTag);
}

describe('RoutingTab import preview', () => {
  it('replaces user rules while keeping panel-managed rules', () => {
    renderWithProviders(<Harness />);
    fireEvent.click(screen.getByRole('tab', { name: /Routing Rules/ }));
    fireEvent.click(screen.getAllByRole('button', { name: /more/i })[0]);
    fireEvent.click(screen.getByText('Import Rules'));
    fireEvent.click(screen.getByRole('button', { name: 'submit-import' }));

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText(/Imported: 2/)).toBeInTheDocument();
    expect(within(dialog).getByText(/skipped from file: 2/)).toBeInTheDocument();

    fireEvent.click(within(dialog).getByRole('radio', { name: 'Replace user rules' }));
    fireEvent.click(within(dialog).getByRole('button', { name: 'Import Rules' }));

    expect(ruleDestinations()).toEqual(['api', 'direct', 'b', 'new1', 'new2']);
  });
});
