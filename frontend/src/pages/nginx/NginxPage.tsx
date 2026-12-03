import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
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
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PlusOutlined, QuestionCircleOutlined, ReloadOutlined, SyncOutlined } from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { useTheme } from '@/hooks/useTheme';
import { HttpUtil } from '@/utils';
import { coreVersion } from '@/lib/coreVersion';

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

interface NginxLocation {
  match: string;
  path: string;
  target: string;
  root: string;
  websocket: boolean;
  rewriteHost: boolean;
  rewriteBody: boolean;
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
};

function FieldLabel({ text, tip }: { text: string; tip?: string }) {
  return (
    <Typography.Text>
      {text}
      {tip ? (
        <Tooltip title={tip}>
          <QuestionCircleOutlined style={{ marginLeft: 6, color: 'var(--ant-color-text-tertiary)' }} />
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
  const [preview, setPreview] = useState<{ http?: string; stream?: string } | null>(null);
  const [applyNotice, setApplyNotice] = useState<string | null>(null);

  const loadStatus = useCallback(async () => {
    const msg = await HttpUtil.get<NginxStatus>('/panel/api/nginx/status', undefined, {
      silent: true,
    });
    if (msg.success) setStatus(msg.obj);
  }, []);

  const loadFront = useCallback(async () => {
    const msg = await HttpUtil.get<NginxFront>('/panel/api/nginx/front', undefined, {
      silent: true,
    });
    if (msg.success && msg.obj) setFront(msg.obj);
  }, []);

  const loadRoutes = useCallback(async () => {
    const msg = await HttpUtil.get<NginxRoute[]>('/panel/api/nginx/routes', undefined, {
      silent: true,
    });
    if (msg.success && msg.obj) setRoutes(msg.obj);
  }, []);

  useEffect(() => {
    void loadStatus();
    void loadFront();
    void loadRoutes();
  }, [loadStatus, loadFront, loadRoutes]);

  useEffect(() => {
    if (!status?.panelCertFile) return;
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

  const saveFront = async () => {
    const msg = await HttpUtil.post<NginxFront>('/panel/api/nginx/front', front, { silent: true });
    if (msg.success) {
      setApplyNotice(null);
      message.success(t('pages.nginx.saved'));
      await loadStatus();
      await loadFront();
    } else {
      setApplyNotice(explainApplyError(msg.msg || ''));
    }
  };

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
    if (lower.includes('nginx -t') || lower.includes('config test')) return t('pages.nginx.testFailed');
    return raw;
  };

  const applyFront = async () => {
    const detected = autoDetectFront(front, front.extraSites);
    const hasCertificate = detected.certFile.trim() !== '' && detected.keyFile.trim() !== '';
    if (detected.enable && !hasCertificate) {
      setApplyNotice(t('pages.nginx.autoEnableNeedsCert'));
      return;
    }
    if (!detected.enable) {
      setApplyNotice(t('pages.nginx.enableFirst'));
      return;
    }
    if (detected.enable !== front.enable || detected.mode !== front.mode) {
      const saved = await HttpUtil.post<NginxFront>('/panel/api/nginx/front', detected, {
        silent: true,
      });
      if (saved.success) {
        setFront(detected);
        message.info(t('pages.nginx.autoEnabled'));
      } else {
        setApplyNotice(explainApplyError(saved.msg || ''));
        return;
      }
    }
    const msg = await HttpUtil.post<{ httpConf: string; streamConf: string; backupDir: string }>(
      '/panel/api/nginx/apply',
    );
    if (msg.success && msg.obj) {
      setPreview({ http: msg.obj.httpConf, stream: msg.obj.streamConf });
      setApplyNotice(null);
      message.success(t('pages.nginx.applySuccess'));
    } else {
      setApplyNotice(explainApplyError(msg.msg || t('pages.nginx.applyFailed')));
    }
    await loadStatus();
    await loadFront();
  };

  const generateRouteCertificate = async () => {
    if (!routeDraft) return;
    const msg = await HttpUtil.post<{ certFile: string; keyFile: string }>(
      '/panel/api/nginx/routes/self-signed-cert',
      { domain: routeDraft.domain || 'route.local' },
      { silent: true },
    );
    if (msg.success && msg.obj) {
      setRouteDraft({ ...routeDraft, certFile: msg.obj.certFile, keyFile: msg.obj.keyFile });
      message.success(t('pages.nginx.saved'));
    } else {
      message.error(msg.msg || t('pages.ops.actionFailed'));
    }
  };

  const saveRoute = async () => {
    if (!routeDraft) return;
    const serialized = locations
      .filter((item) => item.path.trim())
      .map((item) => ({
        match: item.match || 'prefix',
        path: item.path.trim(),
        target: item.target.trim(),
        root: item.root.trim(),
        websocket: item.websocket,
        rewriteHost: item.rewriteHost,
        rewriteBody: item.rewriteBody,
      }));
    const url = routeDraft.id
      ? `/panel/api/nginx/routes/update/${routeDraft.id}`
      : '/panel/api/nginx/routes/add';
    const msg = await HttpUtil.post<NginxRoute>(url, {
      ...routeDraft,
      locations: JSON.stringify(serialized),
      enable: true,
    });
    if (msg.success) {
      setRouteDraft(null);
      await loadRoutes();
      await loadStatus();
    }
  };

  const columns: ColumnsType<NginxRoute> = [
    { title: t('pages.nginx.domainName'), dataIndex: 'domain' },
    {
      title: t('pages.nginx.backend'),
      dataIndex: 'backend',
      render: (value: string) => <Typography.Text code>{value}</Typography.Text>,
    },
    { title: t('pages.nginx.kind'), dataIndex: 'kind', render: (value: string) => <Tag>{value}</Tag> },
    { title: t('pages.nginx.note'), dataIndex: 'note' },
    {
      title: t('more'),
      render: (_, row) => (
        <Space>
          <Button
            size="small"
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
            onClick={() =>
              void HttpUtil.post(`/panel/api/nginx/routes/del/${row.id}`).then(async () => {
                await loadRoutes();
                await loadStatus();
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
    const msg = await HttpUtil.post(`/panel/api/ops/cores/nginx/${action}`);
    if (msg?.success) message.success(t('pages.ops.actionDone'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
    await loadStatus();
  };

  return (
    <ConfigProvider theme={antdThemeConfig}>
      <Layout style={{ minHeight: '100vh' }}>
        <AppSidebar />
        <Layout.Content style={{ padding: 16 }}>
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
              Nginx · {status?.running ? t('pages.ops.runningState') : t('pages.ops.stoppedState')}
              {coreVersion(status?.version) ? ` v${coreVersion(status?.version)}` : ''}
            </span>
            <Button size="small" onClick={() => void coreAction('restart')}>
              {t('pages.ops.restart')}
            </Button>
            <Button size="small" danger onClick={() => void coreAction('stop')}>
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
                  {status.testOutput && <Typography.Text type="danger">{status.testOutput}</Typography.Text>}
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
              description={applyNotice}
              onClose={() => setApplyNotice(null)}
            />
          )}

          <Card
            title={t('pages.nginx.front')}
            extra={
              <Space>
                <Tooltip title={t('pages.nginx.tips.preview')}>
                  <Button
                    onClick={() =>
                      void HttpUtil.get<Record<string, string>>('/panel/api/nginx/preview', undefined, {
                        silent: true,
                      }).then((msg) => setPreview(msg.obj ?? null))
                    }
                  >
                    {t('pages.nginx.preview')}
                  </Button>
                </Tooltip>
                <Tooltip title={t('pages.nginx.tips.apply')}>
                  <Button type="primary" icon={<ReloadOutlined />} onClick={() => void applyFront()}>
                    {t('pages.nginx.apply')}
                  </Button>
                </Tooltip>
                <Tooltip title={t('pages.nginx.tips.remove')}>
                  <Popconfirm
                    title={t('pages.nginx.removeConfirmTitle')}
                    description={t('pages.nginx.removeConfirmContent')}
                    okText={t('remove')}
                    cancelText={t('close')}
                    onConfirm={() => void HttpUtil.post('/panel/api/nginx/remove').then(loadStatus)}
                  >
                    <Button danger>{t('remove')}</Button>
                  </Popconfirm>
                </Tooltip>
              </Space>
            }
          >
            <Row gutter={[12, 12]}>
              <Col span={6}>
                <FieldLabel text={t('enable')} tip={t('pages.nginx.tips.enable')} />
                <div>
                  <Switch checked={front.enable} onChange={(value) => setFront({ ...front, enable: value })} />
                </div>
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.mode')} tip={t('pages.nginx.tips.mode')} />
                <Select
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
                <FieldLabel text={t('pages.nginx.httpsPort')} tip={t('pages.nginx.tips.httpsPort')} />
                <InputNumber
                  style={{ width: '100%' }}
                  value={front.httpsPort}
                  onChange={(value) => setFront({ ...front, httpsPort: Number(value ?? 443) })}
                />
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.internalPort')} tip={t('pages.nginx.tips.internalPort')} />
                {front.mode === 'http' ? (
                  <Typography.Text type="secondary">{t('pages.nginx.httpModeHint')}</Typography.Text>
                ) : (
                  <Space.Compact style={{ width: '100%' }}>
                    <InputNumber
                      style={{ width: '100%' }}
                      value={front.internalTlsPort}
                      onChange={(value) => setFront({ ...front, internalTlsPort: Number(value ?? 8443) })}
                    />
                    <Button
                      icon={<SyncOutlined />}
                      onClick={() => setFront({ ...front, internalTlsPort: 20000 + Math.floor(Math.random() * 40000) })}
                    />
                  </Space.Compact>
                )}
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.hsts')} tip={t('pages.nginx.tips.hsts')} />
                <div>
                  <Switch checked={front.hsts} onChange={(value) => setFront({ ...front, hsts: value })} />
                </div>
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.http2')} tip={t('pages.nginx.tips.http2')} />
                <div>
                  <Switch checked={front.http2} onChange={(value) => setFront({ ...front, http2: value })} />
                </div>
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.gzip')} tip={t('pages.nginx.tips.gzip')} />
                <div>
                  <Switch checked={front.gzip} onChange={(value) => setFront({ ...front, gzip: value })} />
                </div>
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.ocsp')} tip={t('pages.nginx.tips.ocsp')} />
                <div>
                  <Switch checked={front.ocsp} onChange={(value) => setFront({ ...front, ocsp: value })} />
                </div>
              </Col>
              <Col span={12}>
                <FieldLabel text={t('pages.nginx.panelDomain')} tip={t('pages.nginx.tips.panelDomain')} />
                <Input
                  value={front.panelDomain}
                  onChange={(event) => setFront({ ...front, panelDomain: event.target.value })}
                />
              </Col>
              <Col span={12}>
                <FieldLabel text={t('pages.nginx.subDomain')} tip={t('pages.nginx.tips.subDomain')} />
                <Input
                  value={front.subDomain}
                  onChange={(event) => setFront({ ...front, subDomain: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.certFile')} tip={t('pages.nginx.tips.certFile')} />
                <Input
                  value={front.certFile}
                  onChange={(event) => setFront({ ...front, certFile: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.keyFile')} tip={t('pages.nginx.tips.keyFile')} />
                <Input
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
                <FieldLabel text={t('pages.nginx.fallbackRoot')} tip={t('pages.nginx.tips.fallbackRoot')} />
                <Input
                  value={front.fallbackRoot}
                  onChange={(event) => setFront({ ...front, fallbackRoot: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <FieldLabel text={t('pages.nginx.subPath')} tip={t('pages.nginx.tips.subPath')} />
                <Space.Compact style={{ width: '100%' }}>
                  <Input
                    value={front.subPath}
                    onChange={(event) => setFront({ ...front, subPath: event.target.value })}
                  />
                  <Button
                    icon={<SyncOutlined />}
                    onClick={() => setFront({ ...front, subPath: `/sub-${Math.random().toString(16).slice(2, 8)}/` })}
                  />
                </Space.Compact>
              </Col>
              <Col span={12}>
                <FieldLabel text={t('pages.nginx.fallbackUpstream')} tip={t('pages.nginx.tips.fallbackUpstream')} />
                <Input
                  placeholder="https://www.bing.com"
                  value={front.fallbackUpstream}
                  onChange={(event) => setFront({ ...front, fallbackUpstream: event.target.value })}
                />
              </Col>
              <Col span={24}>
                <FieldLabel text={t('pages.nginx.extraSites')} tip={t('pages.nginx.tips.extraSites')} />
                <Input.TextArea
                  rows={5}
                  placeholder={'server {\n    server_name example.com;\n    root /var/www/example;\n}'}
                  value={front.extraSites}
                  onChange={(event) => setFront({ ...front, extraSites: event.target.value })}
                />
              </Col>
              <Col span={24}>
                <Button type="primary" onClick={() => void saveFront()}>
                  {t('save')}
                </Button>
              </Col>
            </Row>
          </Card>

          <Card style={{ marginTop: 16 }} title={t('pages.nginx.routes')}>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              style={{ marginBottom: 12 }}
              onClick={() => {
                setLocations([]);
                setRouteDraft({ domain: '', backend: '', kind: 'http', locations: '', root: '' });
              }}
            >
              {t('add')}
            </Button>
            <Table rowKey="id" size="small" columns={columns} dataSource={routes} pagination={false} />
            <Typography.Text type="secondary">{t('pages.nginx.inboundHint')}</Typography.Text>
          </Card>

          <Card style={{ marginTop: 16 }} title={t('pages.nginx.topology')}>
            <Table
              rowKey="key"
              size="small"
              pagination={false}
              dataSource={[
                ...(front.panelDomain
                  ? [{ key: 'panel', domain: front.panelDomain, backend: `127.0.0.1:${front.internalTlsPort}`, kind: 'panel' }]
                  : []),
                ...(front.subDomain
                  ? [{ key: 'sub', domain: front.subDomain, backend: `127.0.0.1:${front.internalTlsPort}`, kind: 'subscription' }]
                  : []),
                ...routes.map((route) => ({
                  key: `route-${route.id}`,
                  domain: route.domain,
                  backend:
                    route.kind === 'http' ? route.root || route.backend || '(http site)' : route.backend,
                  kind: route.kind,
                })),
              ]}
              columns={[
                { title: t('pages.nginx.domainName'), dataIndex: 'domain' },
                { title: t('pages.nginx.backend'), dataIndex: 'backend' },
                { title: t('pages.nginx.kind'), dataIndex: 'kind' },
              ]}
            />
          </Card>
        </Layout.Content>
      </Layout>

      <Modal
        open={routeDraft !== null}
        title={routeDraft?.id ? t('edit') : t('pages.nginx.addRoute')}
        onCancel={() => setRouteDraft(null)}
        onOk={() => void saveRoute()}
      >
        {routeDraft && (
          <Space direction="vertical" style={{ width: '100%' }}>
            <Input
              placeholder={t('pages.nginx.domainName')}
              value={routeDraft.domain}
              onChange={(event) => setRouteDraft({ ...routeDraft, domain: event.target.value })}
            />
            <Input
              placeholder={t('pages.nginx.backend')}
              value={routeDraft.backend}
              onChange={(event) => setRouteDraft({ ...routeDraft, backend: event.target.value })}
            />
            <Select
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
                  placeholder={t('pages.nginx.root')}
                  value={routeDraft.root}
                  onChange={(event) => setRouteDraft({ ...routeDraft, root: event.target.value })}
                />
                <Input
                  placeholder={t('pages.nginx.certFile')}
                  value={routeDraft.certFile ?? ''}
                  onChange={(event) => setRouteDraft({ ...routeDraft, certFile: event.target.value })}
                />
                <Input
                  placeholder={t('pages.nginx.keyFile')}
                  value={routeDraft.keyFile ?? ''}
                  onChange={(event) => setRouteDraft({ ...routeDraft, keyFile: event.target.value })}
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
                  <Button size="small" onClick={() => void generateRouteCertificate()}>
                    {t('pages.singbox.generateSelfSigned')}
                  </Button>
                </Space>
                {locations.map((location, index) => (
                  <Space key={index} wrap style={{ width: '100%' }}>
                    <Select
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
                    />
                    <Input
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
                            itemIndex === index ? { ...item, rewriteHost: !item.rewriteHost } : item,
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
                            itemIndex === index ? { ...item, rewriteBody: !item.rewriteBody } : item,
                          ),
                        )
                      }
                    >
                      Body
                    </Button>
                    <Button
                      size="small"
                      danger
                      onClick={() => setLocations((current) => current.filter((_, i) => i !== index))}
                    >
                      ×
                    </Button>
                  </Space>
                ))}
                <Button
                  size="small"
                  icon={<PlusOutlined />}
                  onClick={() =>
                    setLocations((current) => [
                      ...current,
                      { match: 'prefix', path: '/', target: '', root: '', websocket: false, rewriteHost: false, rewriteBody: false },
                    ])
                  }
                >
                  {t('pages.nginx.addLocation')}
                </Button>
              </>
            )}
            <Typography.Text type="secondary">{t('pages.nginx.locationsHint')}</Typography.Text>
            <Input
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
        <Input.TextArea rows={12} readOnly value={preview?.http ?? ''} />
        <Typography.Text strong>stream</Typography.Text>
        <Input.TextArea rows={10} readOnly value={preview?.stream ?? ''} />
      </Modal>
    </ConfigProvider>
  );
}
