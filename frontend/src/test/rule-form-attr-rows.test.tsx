import { fireEvent, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import RuleFormModal from '@/pages/xray/routing/RuleFormModal';
import { HttpUtil, Msg } from '@/utils';

import { renderWithProviders } from './test-utils';

describe('RuleFormModal attribute rows', () => {
  afterEach(() => vi.restoreAllMocks());

  const blankRows = () =>
    [...document.querySelectorAll('.ant-form-item')].filter(
      (item) => !item.textContent && !item.querySelector('input, button'),
    );

  it('takes no row in the form until an attribute is added', () => {
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', []));
    renderWithProviders(
      <RuleFormModal
        open
        rule={null}
        inboundTags={[]}
        outboundTags={['direct']}
        balancerTags={[]}
        onClose={vi.fn()}
        onConfirm={vi.fn()}
      />,
    );

    expect(blankRows()).toEqual([]);
    const attributes = screen.getByText('Attributes').closest('.ant-form-item') as HTMLElement;
    fireEvent.click(within(attributes).getByRole('button', { name: 'Add' }));
    fireEvent.change(screen.getByPlaceholderText('Value'), { target: { value: '^/api' } });
    expect(screen.getByDisplayValue('^/api')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(blankRows()).toEqual([]);
  });
});
