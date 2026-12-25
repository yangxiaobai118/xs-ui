import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import InboundTagPreview from '@/pages/inbounds/form/InboundTagPreview';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

const CHECK = {
  unchanged: false,
  valid: true,
  reason: '',
  routingRefs: 2,
  loopbackRefs: 1,
};

beforeEach(() => {
  vi.spyOn(HttpUtil, 'post').mockResolvedValue(new Msg(true, '', CHECK) as never);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('InboundTagPreview', () => {
  it('explains unchanged targets without calling the API', () => {
    renderWithProviders(
      <InboundTagPreview inboundId={7} originalTag="in-443-tcp" tag="in-443-tcp" />,
    );
    expect(screen.getByText(/Advisory only/)).toBeTruthy();
    expect(screen.getByText(/The ID is unchanged/)).toBeTruthy();
    expect(HttpUtil.post).not.toHaveBeenCalled();
  });

  it('shows local routing and loopback references for a usable renamed tag', async () => {
    renderWithProviders(
      <InboundTagPreview inboundId={7} originalTag="in-443-tcp" tag="renamed-443" />,
    );
    await waitFor(
      () => expect(screen.getByText(/2 local routing rule/)).toBeTruthy(),
      { timeout: 2000 },
    );
    expect(screen.getByText(/1 local loopback outbound/)).toBeTruthy();
    expect(HttpUtil.post).toHaveBeenCalledWith(
      '/panel/api/inbounds/checkTag',
      { inboundId: 7, newTag: 'renamed-443' },
      expect.objectContaining({ silent: true }),
    );
  });
});
