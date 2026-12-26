import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  AutoComplete,
  Button,
  Card,
  Col,
  ConfigProvider,
  Input,
  InputNumber,
  message,
  Layout,
  Modal,
  Popconfirm,
  Result,
  Row,
  Select,
  Space,
  Spin,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  PlusOutlined,
  QuestionCircleOutlined,
  ReloadOutlined,
  SyncOutlined,
} from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { useTheme } from '@/hooks/useTheme';
import { usePendingAction } from '@/hooks/usePendingAction';
import { HttpUtil } from '@/utils';
import { coreVersion } from '@/lib/coreVersion';
import { parseConfigSites, parseStreamSites } from './customSites';

interface NginxStatus {
  installed: boolean;
  running: boolean;
  version: string;
  confPath: string;
  testOk: boolean;
  testOutput: string;
  includeOk: boolean;
  httpConfPath: string;
  streamInclude: string;
  routeCount: number;
  panelCertFile: string;
  panelKeyFile: string;
}

interface NginxFront {
  id: number;
  enable: boolean;
  mode: string;
  httpPort: number;
  httpsPort: number;
  internalTlsPort: number;
  panelDomain: string;
  subDomain: string;
  subPath: string;
  certFile: string;
  keyFile: string;
  fallbackRoot: string;
  fallbackUpstream: string;
  extraSites: string;
  hsts: boolean;
  http2: boolean;
  gzip: boolean;
  ocsp: boolean;
  udpPort: number;
  udpTarget: string;
  udpForwards: string;
}

interface NginxRoute {
  id: number;
  domain: string;
  backend: string;
  kind: string;
  root: string;
  certFile: string;
  keyFile: string;
  locations: string;
  note: string;
  enable: boolean;
}

const normalizeLocationTarget = (value: string) => {
  const trimmed = value.trim();
  if (!trimmed || /^[a-z]+:\/\//i.test(trimmed)) return trimmed;
  if (/^(127\.0\.0\.1|localhost|0\.0\.0\.0|\[::1\])(:\d+)?$/i.test(trimmed)) {
    return `http://${trimmed}`;
  }
  return `https://${trimmed}`;
};

interface NginxLocation {
  match: string;
  path: string;
  target: string;
  root: string;
  websocket: boolean;
  rewriteHost: boolean;
  rewriteBody: boolean;
}

interface TopologyLocation {
  key: string;
  path: string;
  target: string;
  kind: string;
}

interface TopologyRow {
  key: string;
  domain: string;
  listen: string;
  backend: string;
  kind: string;
  locations: TopologyLocation[];
}

const defaultFront: NginxFront = {
  id: 1,
  enable: false,
  mode: 'stream',
  httpPort: 80,
  httpsPort: 443,
  internalTlsPort: 8443,
  panelDomain: '',
  subDomain: '',
  subPath: '/sub/',
  certFile: '',
  keyFile: '',
  fallbackRoot: '/var/www/html',
  fallbackUpstream: '',
  extraSites: '',
  hsts: true,
  http2: true,
  gzip: true,
  ocsp: false,
  udpPort: 0,
  udpTarget: '',
  udpForwards: '',
};

function FieldLabel({ text, tip }: { text: string; tip?: string }) {
  return (
    <Typography.Text>
      {text}
      {tip ? (
        <Tooltip title={tip}>
          <QuestionCircleOutlined
            aria-hidden
            style={{ marginLeft: 6, color: 'var(--ant-color-text-tertiary)' }}
          />
        </Tooltip>
      ) : null}
    </Typography.Text>
  );
}

export default function NginxPage() {
  const { t } = useTranslation();
  const { antdThemeConfig } = useTheme();
  const [status, setStatus] = useState<NginxStatus | null>(null);
  const [front, setFront] = useState<NginxFront>(defaultFront);
  const [routes, setRoutes] = useState<NginxRoute[]>([]);
  const [routeDraft, setRouteDraft] = useState<Partial<NginxRoute> | null>(null);
  const [locations, setLocations] = useState<NginxLocation[]>([]);
  const [udpRows, setUdpRows] = useState<{ port: number; target: string }[]>([]);
  const [udpInbounds, setUdpInbounds] = useState<{ tag: string; protocol: string; port: number }[]>(
    [],
  );
  const [locationsJson, setLocationsJson] = useState('');
  const [preview, setPreview] = useState<{ http?: string; stream?: string } | null>(null);
  const [applyNotice, setApplyNotice] = useState<string | null>(null);
  const [applyDetail, setApplyDetail] = useState<string | null>(null);
  const [fetched, setFetched] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [renderedHttp, setRenderedHttp] = useState('');
  const [renderedStream, setRenderedStream] = useState('');
  const { pending, busy, run, actionState } = usePendingAction();
  const [messageApi, messageContextHolder] = message.useMessage();

  // One snapshot for the whole page: the header, the form and the route list
  // must never disagree about which config is live.
  const reload = useCallback(async () => {
    const [statusMsg, frontMsg, routesMsg, renderedMsg] = await Promise.all([
      HttpUtil.get<NginxStatus>('/panel/api/nginx/status', undefined, { silent: true }),
      HttpUtil.get<NginxFront>('/panel/api/nginx/front', undefined, { silent: true }),
      HttpUtil.get<NginxRoute[]>('/panel/api/nginx/routes', undefined, { silent: true }),
      HttpUtil.get<Record<string, string>>('/panel/api/nginx/preview', undefined, { silent: true }),
    ]);
    if (statusMsg.success) setStatus(statusMsg.obj);
    if (frontMsg.success && frontMsg.obj) setFront(frontMsg.obj);
    if (routesMsg.success && routesMsg.obj) setRoutes(routesMsg.obj);
    setRenderedHttp(renderedMsg.success ? (renderedMsg.obj?.http ?? '') : '');
    setRenderedStream(renderedMsg.success ? (renderedMsg.obj?.stream ?? '') : '');
    setLoadError(
      statusMsg.success && frontMsg.success && routesMsg.success
        ? ''
        : statusMsg.msg || frontMsg.msg || routesMsg.msg,
    );
    setFetched(true);
  }, []);

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- page data loads asynchronously
    void reload();
  }, [reload]);

  useEffect(() => {
    if (!status?.panelCertFile) return;
    // oxlint-disable-next-line react/set-state-in-effect -- fill defaults when status arrives
    setFront((current) =>
      current.certFile
        ? current
        : {
            ...current,
            certFile: status.panelCertFile,
            keyFile: current.keyFile || status.panelKeyFile || '',
          },
    );
  }, [status?.panelCertFile, status?.panelKeyFile]);

  useEffect(() => {
    void HttpUtil.get<{ tag: string; protocol: string; port: number }[]>(
      '/panel/api/singbox/inbounds',
      undefined,
      { silent: true },
    ).then((msg) => {
      if (msg.success) {
        const rows = Array.isArray(msg.obj) ? msg.obj : [];
        setUdpInbounds(
          rows.filter((row) => row.protocol === 'tuic' || row.protocol === 'hysteria2'),
        );
      }
    });
  }, []);

  useEffect(() => {
    try {
      const rows = JSON.parse(front.udpForwards || '[]') as { port?: unknown; target?: unknown }[];
      // oxlint-disable-next-line react/set-state-in-effect -- mirror the persisted UUID rows
      setUdpRows(
        Array.isArray(rows)
          ? rows.map((row) => ({ port: Number(row.port) || 0, target: String(row.target ?? '') }))
          : [],
      );
    } catch {
      setUdpRows([]);
    }
  }, [front.udpForwards]);

  const saveFront = async () =>
    run('save', async () => {
      {
        const seen = new Set<number>();
        for (const row of udpRows) {
          const target = row.target.trim();
          if (!Number.isInteger(row.port) || row.port < 1 || row.port > 65535) {
            messageApi.error(t('pages.nginx.udpInvalid'));
            return;
          }
          if (!target || target.includes(' ') || !target.includes(':')) {
            messageApi.error(t('pages.nginx.udpInvalid'));
            return;
          }
          if (seen.has(row.port)) {
            messageApi.error(t('pages.nginx.udpInvalid'));
            return;
          }
          seen.add(row.port);
        }
        front.udpForwards = JSON.stringify(
          udpRows.map((row) => ({ port: row.port, target: row.target.trim() })),
        );
      }
      const msg = await HttpUtil.post<NginxFront>('/panel/api/nginx/front', front, {
        silent: true,
      });
      if (msg.success) {
        clearApplyError();
        messageApi.success(t('pages.nginx.saved'));
        await reload();
      } else {
        showApplyError(msg.msg || '');
      }
    });

  const autoDetectFront = (current: NginxFront, extra: string): NginxFront => {
    const next = { ...current };
    const custom = extra.trim();
    if (!custom) return next;
    next.enable = true;
    if (/\bstream\s*\{|ssl_preread/i.test(custom)) {
      next.mode = 'stream';
    } else if (/listen[^;]*443[^;]*ssl/i.test(custom)) {
      next.mode = 'http';
    }
    if (/Strict-Transport-Security/i.test(custom)) next.hsts = true;
    if (/\bhttp2\b|listen[^;]*http2/i.test(custom)) next.http2 = true;
    if (/\bgzip\s+on\b/i.test(custom)) next.gzip = true;
    if (/ssl_stapling\s+on/i.test(custom)) next.ocsp = true;
    return next;
  };

  const explainApplyError = (raw: string): string => {
    const lower = raw.toLowerCase();
    if (lower.includes('needs a certificate and key')) return t('pages.nginx.autoEnableNeedsCert');
    if (lower.includes('is disabled')) return t('pages.nginx.enableFirst');
    if (lower.includes('cannot serve enabled tcp')) return t('pages.nginx.httpModeRoute');
    if (lower.includes('main-context directive')) return t('pages.nginx.extraSitesMainContext');
    if (lower.includes('nginx -t') || lower.includes('config test'))
      return t('pages.nginx.testFailed');
    return raw;
  };

  // The mapped notice is a short hint; the raw backend answer carries the exact
  // nginx line, so both are shown until the next successful apply.
  const showApplyError = (raw: string) => {
    setApplyNotice(explainApplyError(raw));
    setApplyDetail(raw);
  };

  const clearApplyError = () => {
    setApplyNotice(null);
    setApplyDetail(null);
  };

  const applyFront = async () =>
    run('apply', async () => {
      const detected = autoDetectFront(front, front.extraSites);
      if (!detected.enable) {
        setApplyNotice(t('pages.nginx.enableFirst'));
        setApplyDetail(null);
        return;
      }
      const autoEnabled = detected.enable !== front.enable || detected.mode !== front.mode;
      // Save first: the backend imports the certificate and the hand-written vhost
      // from nginx.conf before it validates, so an empty form still applies.
      const saved = await HttpUtil.post<NginxFront>('/panel/api/nginx/front', detected, {
        silent: true,
      });
      if (!saved.success) {
        showApplyError(saved.msg || '');
        return;
      }
      if (saved.obj) setFront(saved.obj);
      if (autoEnabled) messageApi.info(t('pages.nginx.autoEnabled'));
      const msg = await HttpUtil.post('/panel/api/nginx/apply');
      if (msg.success) {
        clearApplyError();
        messageApi.success(t('pages.nginx.applySuccess'));
        // The apply answer names the written files; the modal shows their content.
        const rendered = await HttpUtil.get<Record<string, string>>(
          '/panel/api/nginx/preview',
          undefined,
          { silent: true },
        );
        if (rendered.success && rendered.obj) setPreview(rendered.obj);
      } else {
        showApplyError(msg.msg || t('pages.nginx.applyFailed'));
      }
      await reload();
    });

  const applyLocationsJson = () => {
    try {
      const parsed: unknown = JSON.parse(locationsJson);
      if (!Array.isArray(parsed)) throw new Error('array required');
      const rows = parsed.map((raw) => {
        const item = (raw ?? {}) as Record<string, unknown>;
        const match = typeof item.match === 'string' ? item.match : 'prefix';
        return {
          match: ['prefix', 'exact', 'regex'].includes(match) ? match : 'prefix',
          path: typeof item.path === 'string' ? item.path : '/',
          target: typeof item.target === 'string' ? normalizeLocationTarget(item.target) : '',
          root: typeof item.root === 'string' ? item.root : '',
          websocket: Boolean(item.websocket),
          rewriteHost: Boolean(item.rewriteHost),
          rewriteBody: Boolean(item.rewriteBody),
        };
      });
      setLocations(rows);
      messageApi.success(t('pages.nginx.locationsJsonApplied'));
    } catch {
      messageApi.error(t('pages.nginx.locationsJsonInvalid'));
    }
  };

  const generateRouteCertificate = async () => {
    const draft = routeDraft;
    if (!draft) return;
    await run('route-cert', async () => {
      const msg = await HttpUtil.post<{ certFile: string; keyFile: string }>(
        '/panel/api/nginx/routes/self-signed-cert',
        { domain: draft.domain || 'route.local' },
        { silent: true },
      );
      if (msg.success && msg.obj) {
        setRouteDraft({ ...draft, certFile: msg.obj.certFile, keyFile: msg.obj.keyFile });
        messageApi.success(t('pages.nginx.saved'));
      } else {
        messageApi.error(msg.msg || t('pages.ops.actionFailed'));
      }
    });
  };

  const saveRoute = async () => {
    const draft = routeDraft;
    if (!draft) return;
    await run('route-save', async () => {
      const serialized = locations
        .filter((item) => item.path.trim())
        .map((item) => ({
          match: item.match || 'prefix',
          path: item.path.trim(),
          target: normalizeLocationTarget(item.target),
          root: item.root.trim(),
          websocket: item.websocket,
          rewriteHost: item.rewriteHost,
          rewriteBody: item.rewriteBody,
        }));
      const url = draft.id
        ? `/panel/api/nginx/routes/update/${draft.id}`
        : '/panel/api/nginx/routes/add';
      const kind = draft.kind === 'http' ? 'http' : 'custom';
      const msg = await HttpUtil.post<NginxRoute>(url, {
        ...draft,
        kind,
        locations: kind === 'http' ? JSON.stringify(serialized) : '',
        enable: true,
      });
      if (msg.success) {
        setRouteDraft(null);
        await reload();
      } else {
        messageApi.error(msg.msg || t('pages.ops.actionFailed'));
      }
    });
  };

  const columns: ColumnsType<NginxRoute> = [
    { title: t('pages.nginx.domainName'), dataIndex: 'domain' },
    {
      title: t('pages.nginx.backend'),
      dataIndex: 'backend',
      render: (value: string) => <Typography.Text code>{value}</Typography.Text>,
    },
    {
      title: t('pages.nginx.kind'),
      dataIndex: 'kind',
      render: (value: string) => <Tag>{value}</Tag>,
    },
    { title: t('pages.nginx.note'), dataIndex: 'note' },
    {
      title: t('more'),
      render: (_, row) => (
        <Space>
          <Button
            size="small"
            disabled={busy}
            onClick={() => {
              setRouteDraft({ ...row });
              try {
                setLocations(row.locations ? JSON.parse(row.locations) : []);
              } catch {
                setLocations([]);
              }
            }}
          >
            {t('edit')}
          </Button>
          <Button
            size="small"
            danger
            {...actionState(`route-del-${row.id}`)}
            onClick={() =>
              void run(`route-del-${row.id}`, async () => {
                await HttpUtil.post(`/panel/api/nginx/routes/del/${row.id}`);
                await reload();
              })
            }
          >
            {t('delete')}
          </Button>
        </Space>
      ),
    },
  ];

  const coreAction = async (action: 'restart' | 'stop') => {
    await run(action, async () => {
      const msg = await HttpUtil.post(`/panel/api/ops/cores/nginx/${action}`);
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await reload();
    });
  };

  // The topology reads the panel's rendered config: that is the final server set
  // (generated + custom) nginx loads, not the form draft.
  const kindByDomain = new Map<string, string>();
  if (front.panelDomain) kindByDomain.set(front.panelDomain.toLowerCase(), 'panel');
  if (front.subDomain) kindByDomain.set(front.subDomain.toLowerCase(), 'subscription');
  for (const route of routes) kindByDomain.set(route.domain.toLowerCase(), route.kind);
  const httpTopologyRows: TopologyRow[] = parseConfigSites(renderedHttp).map((site, index) => ({
    key: `site-${index}`,
    domain: site.domain,
    listen: site.listen,
    backend: site.backend,
    kind:
      site.domain === '_' ? 'default' : (kindByDomain.get(site.domain.toLowerCase()) ?? 'custom'),
    locations: site.locations.map((location, locationIndex) => ({
      key: `site-${index}-location-${locationIndex}`,
      ...location,
    })),
  }));
  const streamTopologyRows: TopologyRow[] = parseStreamSites(renderedStream).map((site, index) => ({
    key: `stream-${index}`,
    domain: site.domain,
    listen: '443 SNI',
    backend: site.backend,
    kind:
      site.domain === 'default'
        ? 'default'
        : (kindByDomain.get(site.domain.toLowerCase()) ??
          (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(site.domain) || site.domain.includes(':')
            ? 'inbound'
            : 'custom')),
    locations: [],
  }));
  const topologyRows: TopologyRow[] = [...httpTopologyRows, ...streamTopologyRows];

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout style={{ minHeight: '100vh' }}>
        <AppSidebar />
        <Layout.Content style={{ padding: 16 }}>
          <Spin
            aria-live="off"
            spinning={!fetched || busy}
            delay={200}
            description={t('loading')}
            size="large"
          >
            {!fetched ? (
              <div className="loading-spacer" />
            ) : loadError ? (
              <Result
                status="error"
                title={t('somethingWentWrong')}
                subTitle={loadError}
                extra={
                  <Button
                    type="primary"
                    {...actionState('reload')}
                    onClick={() => void run('reload', reload)}
                  >
                    {t('refresh')}
                  </Button>
                }
              />
            ) : (
              <>
                <Space style={{ marginBottom: 12 }} wrap>
                  <span
                    style={{
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 6,
                      border: '1px solid var(--ant-color-border)',
                      borderRadius: 999,
                      padding: '2px 10px',
                    }}
                  >
                    <span
                      style={{
                        width: 8,
                        height: 8,
                        borderRadius: '50%',
                        background: status?.running ? '#52c41a' : '#ff4d4f',
                      }}
                    />
                    Nginx ·{' '}
                    {status?.running ? t('pages.ops.runningState') : t('pages.ops.stoppedState')}
                    {coreVersion(status?.version) ? ` v${coreVersion(status?.version)}` : ''}
                  </span>
                  <Button
                    size="small"
                    {...actionState('restart')}
                    onClick={() => void coreAction('restart')}
                  >
                    {t('pages.ops.restart')}
                  </Button>
                  <Button
                    size="small"
                    danger
                    {...actionState('stop')}
                    onClick={() => void coreAction('stop')}
                  >
                    {t('pages.ops.stop')}
                  </Button>
                </Space>
                {status && (
                  <Alert
                    style={{ marginBottom: 16 }}
                    type={!status.installed ? 'warning' : status.testOk ? 'success' : 'error'}
                    showIcon
                    message={
                      !status.installed
                        ? t('pages.nginx.notInstalled')
                        : `${status.version || 'nginx'} · ${status.testOk ? t('pages.nginx.testOk') : t('fail')} · ${t('pages.nginx.routesCount', { count: status.routeCount })}`
                    }
                    description={
                      <Space direction="vertical" size={0}>
                        <Typography.Text type="secondary">{status.httpConfPath}</Typography.Text>
                        <Typography.Text type="secondary">{status.streamInclude}</Typography.Text>
                        {status.testOutput && (
                          <Typography.Text type="danger">{status.testOutput}</Typography.Text>
                        )}
                      </Space>
                    }
                  />
                )}
                {applyNotice && (
                  <Alert
                    style={{ marginBottom: 16 }}
                    type="error"
                    showIcon
                    closable
                    message={t('pages.nginx.applyBlocked')}
                    description={
                      <>
                        <div>{applyNotice}</div>
                        {applyDetail && (
                          <pre
                            style={{
                              margin: '8px 0 0',
                              fontSize: 12,
                              whiteSpace: 'pre-wrap',
                              wordBreak: 'break-word',
                            }}
                          >
                            {applyDetail}
                          </pre>
                        )}
                      </>
                    }
                    onClose={clearApplyError}
                  />
                )}

                <Card
                  title={t('pages.nginx.front')}
                  extra={
                    <Space>
                      <Tooltip title={t('pages.nginx.tips.preview')}>
                        <Button
                          {...actionState('preview')}
                          onClick={() =>
                            void run('preview', async () => {
                              const msg = await HttpUtil.get<Record<string, string>>(
                                '/panel/api/nginx/preview',
                                undefined,
                                { silent: true },
                              );
                              setPreview(msg.obj ?? null);
                            })
                          }
                        >
                          {t('pages.nginx.preview')}
                        </Button>
                      </Tooltip>
                      <Tooltip title={t('pages.nginx.tips.apply')}>
                        <Button
                          type="primary"
                          icon={<ReloadOutlined aria-hidden />}
                          {...actionState('apply')}
                          onClick={() => void applyFront()}
                        >
                          {t('pages.nginx.apply')}
                        </Button>
                      </Tooltip>
                      <Tooltip title={t('pages.nginx.tips.remove')}>
                        <Popconfirm
                          title={t('pages.nginx.removeConfirmTitle')}
                          description={t('pages.nginx.removeConfirmContent')}
                          okText={t('remove')}
                          cancelText={t('close')}
                          okButtonProps={{
                            loading: pending === 'remove',
                            disabled: busy && pending !== 'remove',
                          }}
                          onConfirm={() =>
                            void run('remove', async () => {
                              await HttpUtil.post('/panel/api/nginx/remove');
                              await reload();
                            })
                          }
                        >
                          <Button danger {...actionState('remove')}>
                            {t('remove')}
                          </Button>
                        </Popconfirm>
                      </Tooltip>
                    </Space>
                  }
                >
                  <Row gutter={[12, 12]}>
                    <Col span={6}>
                      <FieldLabel text={t('enable')} tip={t('pages.nginx.tips.enable')} />
                      <div>
                        <Switch
                          aria-label={t('enable')}
                          checked={front.enable}
                          onChange={(value) => setFront({ ...front, enable: value })}
                        />
                      </div>
                    </Col>
                    <Col span={6}>
                      <FieldLabel text={t('pages.nginx.mode')} tip={t('pages.nginx.tips.mode')} />
                      <Select
                        aria-label={t('pages.nginx.mode')}
                        style={{ width: '100%' }}
                        value={front.mode || 'stream'}
                        options={[
                          { value: 'stream', label: t('pages.nginx.modeStream') },
                          { value: 'http', label: t('pages.nginx.modeHttp') },
                        ]}
                        onChange={(mode) => setFront({ ...front, mode })}
                      />
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.httpsPort')}
                        tip={t('pages.nginx.tips.httpsPort')}
                      />
                      <InputNumber
                        aria-label={t('pages.nginx.httpsPort')}
                        style={{ width: '100%' }}
                        value={front.httpsPort}
                        onChange={(value) =>
                          setFront({ ...front, httpsPort: Number(value ?? 443) })
                        }
                      />
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.internalPort')}
                        tip={t('pages.nginx.tips.internalPort')}
                      />
                      {front.mode === 'http' ? (
                        <Typography.Text type="secondary">
                          {t('pages.nginx.httpModeHint')}
                        </Typography.Text>
                      ) : (
                        <Space.Compact style={{ width: '100%' }}>
                          <InputNumber
                            aria-label={t('pages.nginx.internalPort')}
                            style={{ width: '100%' }}
                            value={front.internalTlsPort}
                            onChange={(value) =>
                              setFront({ ...front, internalTlsPort: Number(value ?? 8443) })
                            }
                          />
                          <Button
                            icon={<SyncOutlined aria-hidden />}
                            onClick={() =>
                              setFront({
                                ...front,
                                internalTlsPort: 20000 + Math.floor(Math.random() * 40000),
                              })
                            }
                          />
                        </Space.Compact>
                      )}
                    </Col>
                    <Col span={24}>
                      <FieldLabel
                        text={t('pages.nginx.udpPort')}
                        tip={t('pages.nginx.tips.udpPort')}
                      />
                      {udpRows.map((row, index) => (
                        <Space key={index} style={{ width: '100%', marginBottom: 6 }}>
                          <InputNumber
                            aria-label={t('pages.nginx.udpPort')}
                            style={{ width: 100 }}
                            min={1}
                            max={65535}
                            value={row.port || undefined}
                            onChange={(value) =>
                              setUdpRows((current) =>
                                current.map((item, i) =>
                                  i === index ? { ...item, port: Number(value ?? 0) } : item,
                                ),
                              )
                            }
                          />
                          <AutoComplete
                            aria-label={t('pages.nginx.udpPort')}
                            style={{ flex: 1, minWidth: 260 }}
                            value={row.target}
                            options={udpInbounds.map((ib) => ({
                              value: `127.0.0.1:${ib.port}`,
                              label: `${ib.tag} (${ib.protocol})`,
                            }))}
                            placeholder="127.0.0.1:20443"
                            onChange={(value) =>
                              setUdpRows((current) =>
                                current.map((item, i) =>
                                  i === index ? { ...item, target: value } : item,
                                ),
                              )
                            }
                          />
                          <Button
                            danger
                            onClick={() =>
                              setUdpRows((current) => current.filter((_, i) => i !== index))
                            }
                          >
                            删除
                          </Button>
                        </Space>
                      ))}
                      <Button
                        size="small"
                        onClick={() =>
                          setUdpRows((current) => [...current, { port: 0, target: '' }])
                        }
                      >
                        + 添加 UDP 转发
                      </Button>
                    </Col>
                    <Col span={6}>
                      <FieldLabel text={t('pages.nginx.hsts')} tip={t('pages.nginx.tips.hsts')} />
                      <div>
                        <Switch
                          aria-label={t('pages.nginx.hsts')}
                          checked={front.hsts}
                          onChange={(value) => setFront({ ...front, hsts: value })}
                        />
                      </div>
                    </Col>
                    <Col span={6}>
                      <FieldLabel text={t('pages.nginx.http2')} tip={t('pages.nginx.tips.http2')} />
                      <div>
                        <Switch
                          aria-label={t('pages.nginx.http2')}
                          checked={front.http2}
                          onChange={(value) => setFront({ ...front, http2: value })}
                        />
                      </div>
                    </Col>
                    <Col span={6}>
                      <FieldLabel text={t('pages.nginx.gzip')} tip={t('pages.nginx.tips.gzip')} />
                      <div>
                        <Switch
                          aria-label={t('pages.nginx.gzip')}
                          checked={front.gzip}
                          onChange={(value) => setFront({ ...front, gzip: value })}
                        />
                      </div>
                    </Col>
                    <Col span={6}>
                      <FieldLabel text={t('pages.nginx.ocsp')} tip={t('pages.nginx.tips.ocsp')} />
                      <div>
                        <Switch
                          aria-label={t('pages.nginx.ocsp')}
                          checked={front.ocsp}
                          onChange={(value) => setFront({ ...front, ocsp: value })}
                        />
                      </div>
                    </Col>
                    <Col span={12}>
                      <FieldLabel
                        text={t('pages.nginx.panelDomain')}
                        tip={t('pages.nginx.tips.panelDomain')}
                      />
                      <Input
                        aria-label={t('pages.nginx.panelDomain')}
                        value={front.panelDomain}
                        onChange={(event) =>
                          setFront({ ...front, panelDomain: event.target.value })
                        }
                      />
                    </Col>
                    <Col span={12}>
                      <FieldLabel
                        text={t('pages.nginx.subDomain')}
                        tip={t('pages.nginx.tips.subDomain')}
                      />
                      <Input
                        aria-label={t('pages.nginx.subDomain')}
                        value={front.subDomain}
                        onChange={(event) => setFront({ ...front, subDomain: event.target.value })}
                      />
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.certFile')}
                        tip={t('pages.nginx.tips.certFile')}
                      />
                      <Input
                        aria-label={t('pages.nginx.certFile')}
                        value={front.certFile}
                        onChange={(event) => setFront({ ...front, certFile: event.target.value })}
                      />
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.keyFile')}
                        tip={t('pages.nginx.tips.keyFile')}
                      />
                      <Input
                        aria-label={t('pages.nginx.keyFile')}
                        value={front.keyFile}
                        onChange={(event) => setFront({ ...front, keyFile: event.target.value })}
                      />
                      {status?.panelCertFile ? (
                        <Button
                          size="small"
                          style={{ marginTop: 8 }}
                          onClick={() =>
                            setFront({
                              ...front,
                              certFile: status.panelCertFile,
                              keyFile: status.panelKeyFile ?? '',
                            })
                          }
                        >
                          {t('pages.nginx.usePanelCert')}
                        </Button>
                      ) : null}
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.fallbackRoot')}
                        tip={t('pages.nginx.tips.fallbackRoot')}
                      />
                      <Input
                        aria-label={t('pages.nginx.fallbackRoot')}
                        value={front.fallbackRoot}
                        onChange={(event) =>
                          setFront({ ...front, fallbackRoot: event.target.value })
                        }
                      />
                    </Col>
                    <Col span={6}>
                      <FieldLabel
                        text={t('pages.nginx.subPath')}
                        tip={t('pages.nginx.tips.subPath')}
                      />
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          aria-label={t('pages.nginx.subPath')}
                          value={front.subPath}
                          onChange={(event) => setFront({ ...front, subPath: event.target.value })}
                        />
                        <Button
                          icon={<SyncOutlined aria-hidden />}
                          onClick={() =>
                            setFront({
                              ...front,
                              subPath: `/sub-${Math.random().toString(16).slice(2, 8)}/`,
                            })
                          }
                        />
                      </Space.Compact>
                    </Col>
                    <Col span={12}>
                      <FieldLabel
                        text={t('pages.nginx.fallbackUpstream')}
                        tip={t('pages.nginx.tips.fallbackUpstream')}
                      />
                      <Input
                        aria-label={t('pages.nginx.fallbackUpstream')}
                        placeholder="https://www.bing.com"
                        value={front.fallbackUpstream}
                        onChange={(event) =>
                          setFront({ ...front, fallbackUpstream: event.target.value })
                        }
                      />
                    </Col>
                    <Col span={24}>
                      <FieldLabel
                        text={t('pages.nginx.extraSites')}
                        tip={t('pages.nginx.tips.extraSites')}
                      />
                      <Input.TextArea
                        aria-label={t('pages.nginx.extraSites')}
                        rows={5}
                        placeholder={
                          'server {\n    server_name example.com;\n    root /var/www/example;\n}'
                        }
                        value={front.extraSites}
                        onChange={(event) => setFront({ ...front, extraSites: event.target.value })}
                      />
                    </Col>
                    <Col span={24}>
                      <Button
                        type="primary"
                        {...actionState('save')}
                        onClick={() => void saveFront()}
                      >
                        {t('save')}
                      </Button>
                    </Col>
                  </Row>
                </Card>

                <Card style={{ marginTop: 16 }} title={t('pages.nginx.routes')}>
                  <Button
                    type="primary"
                    icon={<PlusOutlined aria-hidden />}
                    style={{ marginBottom: 12 }}
                    disabled={busy}
                    onClick={() => {
                      setLocations([]);
                      setRouteDraft({
                        domain: '',
                        backend: '',
                        kind: 'http',
                        locations: '',
                        root: '',
                      });
                    }}
                  >
                    {t('add')}
                  </Button>
                  <Table
                    rowKey="id"
                    size="small"
                    columns={columns}
                    dataSource={routes}
                    pagination={false}
                  />
                  <Typography.Text type="secondary">{t('pages.nginx.inboundHint')}</Typography.Text>
                </Card>

                <Card style={{ marginTop: 16 }} title={t('pages.nginx.topology')}>
                  <Table
                    rowKey="key"
                    size="small"
                    pagination={false}
                    dataSource={topologyRows}
                    expandable={{
                      rowExpandable: (row) => row.locations.length > 0,
                      expandedRowRender: (row) => (
                        <Table
                          rowKey="key"
                          size="small"
                          pagination={false}
                          dataSource={row.locations}
                          columns={[
                            { title: t('pages.nginx.locationPath'), dataIndex: 'path' },
                            { title: t('pages.nginx.backend'), dataIndex: 'target' },
                            { title: t('pages.nginx.kind'), dataIndex: 'kind' },
                          ]}
                        />
                      ),
                    }}
                    columns={[
                      { title: t('pages.nginx.domainName'), dataIndex: 'domain' },
                      { title: t('pages.nginx.listen'), dataIndex: 'listen' },
                      { title: t('pages.nginx.backend'), dataIndex: 'backend' },
                      { title: t('pages.nginx.kind'), dataIndex: 'kind' },
                    ]}
                  />
                </Card>
              </>
            )}
          </Spin>
        </Layout.Content>
      </Layout>

      <Modal
        open={routeDraft !== null}
        title={routeDraft?.id ? t('edit') : t('pages.nginx.addRoute')}
        onCancel={() => setRouteDraft(null)}
        onOk={() => void saveRoute()}
        confirmLoading={pending === 'route-save'}
        okButtonProps={{ disabled: busy && pending !== 'route-save' }}
        cancelButtonProps={{ disabled: busy }}
      >
        {routeDraft && (
          <Space direction="vertical" style={{ width: '100%' }}>
            <Input
              aria-label={t('pages.nginx.domainName')}
              placeholder={t('pages.nginx.domainName')}
              value={routeDraft.domain}
              onChange={(event) => setRouteDraft({ ...routeDraft, domain: event.target.value })}
            />
            <Input
              aria-label={t('pages.nginx.backend')}
              placeholder={t('pages.nginx.backend')}
              value={routeDraft.backend}
              onChange={(event) => setRouteDraft({ ...routeDraft, backend: event.target.value })}
            />
            <Typography.Text type="secondary">{t('pages.nginx.tips.backend')}</Typography.Text>
            <Select
              aria-label={t('pages.nginx.kind')}
              value={routeDraft.kind ?? 'http'}
              onChange={(kind) => setRouteDraft({ ...routeDraft, kind })}
              options={[
                { value: 'http', label: 'HTTP site (locations)' },
                { value: 'custom', label: 'TCP / SNI route' },
              ]}
            />
            {routeDraft.kind === 'http' && (
              <>
                <Input
                  aria-label={t('pages.nginx.root')}
                  placeholder={t('pages.nginx.root')}
                  value={routeDraft.root}
                  onChange={(event) => setRouteDraft({ ...routeDraft, root: event.target.value })}
                />
                <Input
                  aria-label={t('pages.nginx.certFile')}
                  placeholder={t('pages.nginx.certFile')}
                  value={routeDraft.certFile ?? ''}
                  onChange={(event) =>
                    setRouteDraft({ ...routeDraft, certFile: event.target.value })
                  }
                />
                <Input
                  aria-label={t('pages.nginx.keyFile')}
                  placeholder={t('pages.nginx.keyFile')}
                  value={routeDraft.keyFile ?? ''}
                  onChange={(event) =>
                    setRouteDraft({ ...routeDraft, keyFile: event.target.value })
                  }
                />
                <Space wrap>
                  {status?.panelCertFile ? (
                    <Button
                      size="small"
                      onClick={() =>
                        setRouteDraft({
                          ...routeDraft,
                          certFile: status.panelCertFile,
                          keyFile: status.panelKeyFile ?? '',
                        })
                      }
                    >
                      {t('pages.nginx.usePanelCert')}
                    </Button>
                  ) : null}
                  <Button
                    size="small"
                    {...actionState('route-cert')}
                    onClick={() => void generateRouteCertificate()}
                  >
                    {t('pages.singbox.generateSelfSigned')}
                  </Button>
                </Space>
                {locations.map((location, index) => (
                  <Space key={index} wrap style={{ width: '100%' }}>
                    <Select
                      aria-label={t('pages.nginx.kind')}
                      style={{ width: 110 }}
                      value={location.match || 'prefix'}
                      options={[
                        { value: 'prefix', label: 'prefix' },
                        { value: 'exact', label: '= exact' },
                        { value: 'regex', label: '~ regex' },
                      ]}
                      onChange={(value) =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index ? { ...item, match: value } : item,
                          ),
                        )
                      }
                    />
                    <Input
                      aria-label={t('pages.nginx.locationPath')}
                      style={{ width: 130 }}
                      placeholder="/api/"
                      value={location.path}
                      onChange={(event) =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index ? { ...item, path: event.target.value } : item,
                          ),
                        )
                      }
                    />
                    <Input
                      aria-label={t('pages.nginx.backend')}
                      style={{ width: 220 }}
                      placeholder="http://127.0.0.1:3000"
                      value={location.target}
                      onChange={(event) =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index ? { ...item, target: event.target.value } : item,
                          ),
                        )
                      }
                      onBlur={() =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index
                              ? { ...item, target: normalizeLocationTarget(item.target) }
                              : item,
                          ),
                        )
                      }
                    />
                    <Input
                      aria-label={t('pages.nginx.root')}
                      style={{ width: 160 }}
                      placeholder={t('pages.nginx.root')}
                      value={location.root}
                      onChange={(event) =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index ? { ...item, root: event.target.value } : item,
                          ),
                        )
                      }
                    />
                    <Button
                      size="small"
                      type={location.websocket ? 'primary' : 'default'}
                      onClick={() =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index ? { ...item, websocket: !item.websocket } : item,
                          ),
                        )
                      }
                    >
                      WS
                    </Button>
                    <Button
                      size="small"
                      type={location.rewriteHost ? 'primary' : 'default'}
                      onClick={() =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index
                              ? { ...item, rewriteHost: !item.rewriteHost }
                              : item,
                          ),
                        )
                      }
                    >
                      Host
                    </Button>
                    <Button
                      size="small"
                      type={location.rewriteBody ? 'primary' : 'default'}
                      onClick={() =>
                        setLocations((current) =>
                          current.map((item, itemIndex) =>
                            itemIndex === index
                              ? { ...item, rewriteBody: !item.rewriteBody }
                              : item,
                          ),
                        )
                      }
                    >
                      Body
                    </Button>
                    <Button
                      size="small"
                      danger
                      onClick={() =>
                        setLocations((current) => current.filter((_, i) => i !== index))
                      }
                    >
                      ×
                    </Button>
                  </Space>
                ))}
                <Button
                  size="small"
                  icon={<PlusOutlined aria-hidden />}
                  onClick={() =>
                    setLocations((current) => [
                      ...current,
                      {
                        match: 'prefix',
                        path: '/',
                        target: '',
                        root: '',
                        websocket: false,
                        rewriteHost: false,
                        rewriteBody: false,
                      },
                    ])
                  }
                >
                  {t('pages.nginx.addLocation')}
                </Button>
                <Input.TextArea
                  aria-label="Locations JSON"
                  rows={3}
                  placeholder={t('pages.nginx.locationsJsonPlaceholder')}
                  value={locationsJson}
                  onChange={(event) => setLocationsJson(event.target.value)}
                />
                <Button size="small" onClick={applyLocationsJson}>
                  {t('pages.nginx.parseLocationsJson')}
                </Button>
              </>
            )}
            <Typography.Text type="secondary">{t('pages.nginx.locationsHint')}</Typography.Text>
            <Input
              aria-label={t('pages.nginx.note')}
              placeholder={t('pages.nginx.note')}
              value={routeDraft.note}
              onChange={(event) => setRouteDraft({ ...routeDraft, note: event.target.value })}
            />
          </Space>
        )}
      </Modal>

      <Modal
        open={preview !== null}
        width={900}
        title={t('pages.nginx.preview')}
        footer={null}
        onCancel={() => setPreview(null)}
      >
        <Typography.Text strong>http</Typography.Text>
        <Input.TextArea aria-label="http" rows={12} readOnly value={preview?.http ?? ''} />
        <Typography.Text strong>stream</Typography.Text>
        <Input.TextArea aria-label="stream" rows={10} readOnly value={preview?.stream ?? ''} />
      </Modal>
    </ConfigProvider>
  );
}
