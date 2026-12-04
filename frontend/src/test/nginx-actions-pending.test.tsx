import { ConfigProvider } from 'antd';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NginxPage from '@/pages/nginx/NginxPage';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

vi.mock('@/layouts/AppSidebar', () => ({ default: () => null }));
// Static message toasts schedule timers outside the React root, which outlive the
// jsdom teardown; the assertions only need the requests and button states.
vi.mock('antd', async (importOriginal) => {
  const actual = await importOriginal<typeof import('antd')>();
  return {
    ...actual,
    message: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() },
  };
});

const front = {
  id: 1,
  enable: true,
  mode: 'http',
  httpPort: 80,
  httpsPort: 443,
  internalTlsPort: 8443,
  panelDomain: '',
  subDomain: '',
  subPath: '/sub/',
  certFile: '/etc/ssl/panel.crt',
  keyFile: '/etc/ssl/panel.key',
  fallbackRoot: '/var/www/html',
  fallbackUpstream: '',
  extraSites: '',
  hsts: true,
  http2: true,
  gzip: true,
  ocsp: false,
};

const status = {
  installed: true,
  running: true,
  version: 'nginx/1.24.0',
  confPath: '/etc/nginx/nginx.conf',
  testOk: true,
  testOutput: '',
  includeOk: true,
  httpConfPath: '/etc/nginx/conf.d/xs-ui-front-http.conf',
  streamInclude: '/etc/nginx/xs-ui-stream.conf',
  routeCount: 0,
  panelCertFile: '/etc/ssl/panel.crt',
  panelKeyFile: '/etc/ssl/panel.key',
};

function renderPage() {
  return renderWithProviders(
    <ConfigProvider theme={{ token: { motion: false } }}>
      <NginxPage />
    </ConfigProvider>,
  );
}

async function waitForFrontLoaded() {
  await waitFor(() => {
    expect(screen.getByDisplayValue('/etc/ssl/panel.crt')).toBeTruthy();
  });
}

function button(name: string): HTMLButtonElement {
  return screen.getByRole('button', { name }) as HTMLButtonElement;
}

describe('nginx action buttons while a request runs', () => {
  beforeEach(() => {
    vi.spyOn(HttpUtil, 'get').mockImplementation(async (url: string) => {
      if (url === '/panel/api/nginx/status') return new Msg(true, '', status);
      if (url === '/panel/api/nginx/front') return new Msg(true, '', front);
      if (url === '/panel/api/nginx/routes') return new Msg(true, '', []);
      return new Msg(true, '', {});
    });
  });

  afterEach(() => vi.restoreAllMocks());

  it('marks the apply as running and locks every other action until it settles', async () => {
    let finish!: (msg: Msg<never>) => void;
    const post = vi.spyOn(HttpUtil, 'post').mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderPage();
    await waitForFrontLoaded();
    const apply = screen.getByRole('button', { name: /Apply and reload/ }) as HTMLButtonElement;
    fireEvent.click(apply);
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
    expect(post.mock.calls[0]?.[0]).toBe('/panel/api/nginx/front');

    // The running control reports its state; the rest of the page waits.
    await waitFor(() => expect(apply.classList.contains('ant-btn-loading')).toBe(true));
    for (const name of ['Save', 'Preview', 'Restart', 'Stop', 'Remove']) {
      expect(button(name).disabled, `${name} must be disabled while applying`).toBe(true);
    }
    fireEvent.click(apply);
    fireEvent.click(button('Save'));
    expect(post).toHaveBeenCalledTimes(1);

    finish({ success: false, msg: 'nginx -t rejected the generated config', obj: null });
    expect(await screen.findByText(/nginx config test failed/)).toBeTruthy();
    expect(screen.getByText('nginx -t rejected the generated config')).toBeTruthy();
    await waitFor(() => expect(button('Save').disabled).toBe(false));
    await waitFor(() =>
      expect(
        screen
          .getByRole('button', { name: /Apply and reload/ })
          .classList.contains('ant-btn-loading'),
      ).toBe(false),
    );
  });

  it('explains a main-context directive in the custom server config', async () => {
    const raw =
      'custom server config line 2: "user" is a main-context directive and cannot go inside http; move it into nginx.conf';
    const post = vi
      .spyOn(HttpUtil, 'post')
      .mockResolvedValue({ success: false, msg: raw, obj: null });
    renderPage();
    await waitForFrontLoaded();
    fireEvent.click(screen.getByRole('button', { name: /Apply and reload/ }));
    expect(await screen.findByText(/Custom server config is http-level only/)).toBeTruthy();
    expect(screen.getByText(raw)).toBeTruthy();
    expect(post.mock.calls[0]?.[0]).toBe('/panel/api/nginx/front');
  });

  it('keeps restart and stop locked while the nginx core call is pending', async () => {
    let finish!: (msg: Msg<never>) => void;
    const post = vi.spyOn(HttpUtil, 'post').mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderPage();
    await waitForFrontLoaded();
    const restart = button('Restart');
    fireEvent.click(restart);
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
    expect(post.mock.calls[0]?.[0]).toBe('/panel/api/ops/cores/nginx/restart');
    await waitFor(() => expect(restart.classList.contains('ant-btn-loading')).toBe(true));
    expect(button('Stop').disabled).toBe(true);

    fireEvent.click(button('Stop'));
    expect(post).toHaveBeenCalledTimes(1);

    finish({ success: true, msg: '', obj: null });
    await waitFor(() => expect(button('Stop').disabled).toBe(false));
    await waitFor(() =>
      expect(button('Restart').classList.contains('ant-btn-loading')).toBe(false),
    );
  });
});
