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
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { PlusOutlined, ReloadOutlined, SyncOutlined } from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { useTheme } from '@/hooks/useTheme';
import { HttpUtil } from '@/utils';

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
}

interface NginxFront {
  id: number;
  enable: boolean;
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
  hsts: boolean;
}

interface NginxRoute {
  id: number;
  domain: string;
  backend: string;
  kind: string;
  locations: string;
  note: string;
  enable: boolean;
}

const defaultFront: NginxFront = {
  id: 1,
  enable: false,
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
  hsts: true,
};

export default function NginxPage() {
  const { t } = useTranslation();
  const { antdThemeConfig } = useTheme();
  const [status, setStatus] = useState<NginxStatus | null>(null);
  const [front, setFront] = useState<NginxFront>(defaultFront);
  const [routes, setRoutes] = useState<NginxRoute[]>([]);
  const [routeDraft, setRouteDraft] = useState<Partial<NginxRoute> | null>(null);
  const [preview, setPreview] = useState<{ http?: string; stream?: string } | null>(null);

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

  const saveFront = async () => {
    const msg = await HttpUtil.post<NginxFront>('/panel/api/nginx/front', front);
    if (msg.success) {
      await loadStatus();
      await loadFront();
    }
  };

  const saveRoute = async () => {
    if (!routeDraft) return;
    const url = routeDraft.id
      ? `/panel/api/nginx/routes/update/${routeDraft.id}`
      : '/panel/api/nginx/routes/add';
    const msg = await HttpUtil.post<NginxRoute>(url, { ...routeDraft, enable: true });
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
          <Button size="small" onClick={() => setRouteDraft({ ...row })}>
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
            <Tag color={status?.running ? 'green' : 'red'}>
              {status?.running ? 'Running' : 'Stopped'}
            </Tag>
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

          <Card
            title={t('pages.nginx.front')}
            extra={
              <Space>
                <Button
                  onClick={() =>
                    void HttpUtil.get<Record<string, string>>('/panel/api/nginx/preview', undefined, {
                      silent: true,
                    }).then((msg) => setPreview(msg.obj ?? null))
                  }
                >
                  {t('pages.nginx.preview')}
                </Button>
                <Button
                  type="primary"
                  icon={<ReloadOutlined />}
                  onClick={() =>
                    void HttpUtil.post('/panel/api/nginx/apply').then(async () => {
                      await loadStatus();
                      await loadFront();
                    })
                  }
                >
                  {t('pages.nginx.apply')}
                </Button>
                <Button danger onClick={() => void HttpUtil.post('/panel/api/nginx/remove').then(loadStatus)}>
                  {t('remove')}
                </Button>
              </Space>
            }
          >
            <Row gutter={[12, 12]}>
              <Col span={6}>
                <Typography.Text>{t('enable')}</Typography.Text>
                <div>
                  <Switch checked={front.enable} onChange={(value) => setFront({ ...front, enable: value })} />
                </div>
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.httpsPort')}</Typography.Text>
                <InputNumber
                  style={{ width: '100%' }}
                  value={front.httpsPort}
                  onChange={(value) => setFront({ ...front, httpsPort: Number(value ?? 443) })}
                />
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.internalPort')}</Typography.Text>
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
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.hsts')}</Typography.Text>
                <div>
                  <Switch checked={front.hsts} onChange={(value) => setFront({ ...front, hsts: value })} />
                </div>
              </Col>
              <Col span={12}>
                <Typography.Text>{t('pages.nginx.panelDomain')}</Typography.Text>
                <Input
                  value={front.panelDomain}
                  onChange={(event) => setFront({ ...front, panelDomain: event.target.value })}
                />
              </Col>
              <Col span={12}>
                <Typography.Text>{t('pages.nginx.subDomain')}</Typography.Text>
                <Input
                  value={front.subDomain}
                  onChange={(event) => setFront({ ...front, subDomain: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.certFile')}</Typography.Text>
                <Input
                  value={front.certFile}
                  onChange={(event) => setFront({ ...front, certFile: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.keyFile')}</Typography.Text>
                <Input
                  value={front.keyFile}
                  onChange={(event) => setFront({ ...front, keyFile: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.fallbackRoot')}</Typography.Text>
                <Input
                  value={front.fallbackRoot}
                  onChange={(event) => setFront({ ...front, fallbackRoot: event.target.value })}
                />
              </Col>
              <Col span={6}>
                <Typography.Text>{t('pages.nginx.subPath')}</Typography.Text>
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
                <Typography.Text>{t('pages.nginx.fallbackUpstream')}</Typography.Text>
                <Input
                  placeholder="https://www.bing.com"
                  value={front.fallbackUpstream}
                  onChange={(event) => setFront({ ...front, fallbackUpstream: event.target.value })}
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
              onClick={() => setRouteDraft({ domain: '', backend: '', kind: 'http', locations: '' })}
            >
              {t('add')}
            </Button>
            <Table rowKey="id" size="small" columns={columns} dataSource={routes} pagination={false} />
            <Typography.Text type="secondary">{t('pages.nginx.inboundHint')}</Typography.Text>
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
              <Input.TextArea
                rows={5}
                placeholder={'[{"path":"/api/","target":"http://127.0.0.1:3000","websocket":true}]'}
                value={routeDraft.locations}
                onChange={(event) =>
                  setRouteDraft({ ...routeDraft, locations: event.target.value })
                }
              />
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
