import { useState } from 'react';
import { createMemoryRouter, Link, RouterProvider, useLocation } from 'react-router';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { ConfigProvider } from 'antd';
import { describe, expect, it } from 'vitest';

import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard';
import { renderWithProviders } from './test-utils';

function GuardHarness({ initialDirty = false }: { initialDirty?: boolean }) {
  const [dirty, setDirty] = useState(initialDirty);
  const location = useLocation();
  const { modalHolder } = useUnsavedChangesGuard({ dirty });

  return (
    <ConfigProvider theme={{ token: { motion: false } }}>
      {modalHolder}
      <div data-testid="path">{location.pathname + location.hash}</div>
      <button type="button" onClick={() => setDirty((value) => !value)}>
        Toggle dirty ({dirty ? 'dirty' : 'clean'})
      </button>
      <Link to="/other">Go other</Link>
      <Link to="/current#tab2">Go hash</Link>
    </ConfigProvider>
  );
}

function renderGuard(initialDirty = false) {
  const router = createMemoryRouter(
    [
      { path: '/current', element: <GuardHarness initialDirty={initialDirty} /> },
      { path: '/other', element: <div data-testid="other">Other page</div> },
    ],
    { initialEntries: ['/current'] },
  );
  renderWithProviders(
    <ConfigProvider theme={{ token: { motion: false } }}>
      <RouterProvider router={router} />
    </ConfigProvider>,
  );
}

describe('useUnsavedChangesGuard', () => {
  it('allows navigation without prompting when clean', async () => {
    renderGuard(false);
    fireEvent.click(screen.getByRole('link', { name: 'Go other' }));
    await waitFor(() => expect(screen.getByTestId('other')).toBeTruthy());
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('blocks navigation when dirty, stays on cancel, and proceeds on leave', async () => {
    renderGuard(true);
    fireEvent.click(screen.getByRole('link', { name: 'Go other' }));

    const dialog = await screen.findByRole('dialog');
    expect(
      within(dialog).getByText('You have unsaved changes. Leave this page and discard them?'),
    ).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.getByTestId('path').textContent).toBe('/current'));

    fireEvent.click(screen.getByRole('link', { name: 'Go other' }));
    const second = await screen.findByRole('dialog');
    fireEvent.click(within(second).getByRole('button', { name: 'Leave' }));
    await waitFor(() => expect(screen.getByTestId('other')).toBeTruthy());
  });

  it('ignores hash-only navigation even when dirty', async () => {
    renderGuard(true);
    fireEvent.click(screen.getByRole('link', { name: 'Go hash' }));
    await waitFor(() => expect(screen.getByTestId('path').textContent).toBe('/current#tab2'));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('registers beforeunload only while dirty', async () => {
    renderGuard(true);
    const dirtyEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(dirtyEvent);
    expect(dirtyEvent.defaultPrevented).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: /Toggle dirty/ }));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: /Toggle dirty \(clean\)/ })).toBeTruthy(),
    );
    const cleanEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(cleanEvent);
    expect(cleanEvent.defaultPrevented).toBe(false);
  });
});
