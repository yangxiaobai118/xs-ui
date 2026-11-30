import { useCallback, useEffect, useMemo, useState } from 'react';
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
import { PlusOutlined, ReloadOutlined, SettingOutlined, SyncOutlined } from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { useTheme } from '@/hooks/useTheme';
import { HttpUtil } from '@/utils';

interface ProtocolSpec {
  name: string;
  transports: string[];
  securities: string[];
  needs: string[];
}

interface SingboxInboundView {
  id: number;
  tag: string;
  protocol: string;
  listen: string;
  port: number;
  frontDomain: string;
  security: string;
  network: string;
  sni: string;
  alpn: string;
  enable: boolean;
  clientCount: number;
  up: number;
  down: number;
}

interface SingboxStatus {
  installed: boolean;
  running: boolean;
  pid: number;
  version: string;
  configPath: string;
  logPath: string;
  statsAddr: string;
  lastError: string;
  panelCertFile: string;
  panelKeyFile: string;
}

interface SingboxClient {
  id: number;
  inboundId: number;
  name: string;
  uuid: string;
  password: string;
  flow: string;
  subId: string;
  enable: boolean;
}

type InboundDraft = Partial<SingboxInboundView> & {
  protocol: string;
  tag: string;
  port: number;
  listen: string;
  security: string;
  network: string;
  path: string;
  hostHeader: string;
  alpn: string;
  certFile: string;
  keyFile: string;
  realityDest: string;
  realityPrivateKey: string;
  realityShortIds: string;
  method: string;
  password: string;
  settings: string;
};

function emptyDraft(): InboundDraft {
  return {
    protocol: 'anytls',
    tag: '',
    port: 20443,
    listen: '127.0.0.1',
    security: 'tls',
    network: 'tcp',
    path: '',
    hostHeader: '',
    alpn: '',
    certFile: '',
    keyFile: '',
    realityDest: '',
    realityPrivateKey: '',
    realityShortIds: '',
    method: '',
    password: '',
    settings: '',
  };
}

const randomHex = (length: number) =>
  Array.from({ length }, () => Math.floor(Math.random() * 16).toString(16)).join('');

export default function SingboxPage() {
  const { t } = useTranslation();
  const { antdThemeConfig } = useTheme();
  const [status, setStatus] = useState<SingboxStatus | null>(null);
  const [realityPublic, setRealityPublic] = useState('');
  const [inbounds, setInbounds] = useState<SingboxInboundView[]>([]);
  const [protocols, setProtocols] = useState<ProtocolSpec[]>([]);
  const [draft, setDraft] = useState<InboundDraft | null>(null);
  const [clientInbound, setClientInbound] = useState<SingboxInboundView | null>(null);
  const [clients, setClients] = useState<SingboxClient[]>([]);
  const [clientDraft, setClientDraft] = useState<Partial<SingboxClient> | null>(null);
  const [configText, setConfigText] = useState<string | null>(null);
  const [logs, setLogs] = useState<string[] | null>(null);
  const [installVersion, setInstallVersion] = useState('');

  const loadStatus = useCallback(async () => {
    const msg = await HttpUtil.get<SingboxStatus>('/panel/api/singbox/status', undefined, {
      silent: true,
    });
    if (msg.success) setStatus(msg.obj);
  }, []);

  const loadInbounds = useCallback(async () => {
    const msg = await HttpUtil.get<SingboxInboundView[]>('/panel/api/singbox/inbounds', undefined, {
      silent: true,
    });
    if (msg.success && msg.obj) setInbounds(msg.obj);
  }, []);

  const loadClients = useCallback(async (inboundId: number) => {
    const msg = await HttpUtil.get<SingboxClient[]>(
      `/panel/api/singbox/inbounds/${inboundId}/clients`,
      undefined,
      { silent: true },
    );
    if (msg.success && msg.obj) setClients(msg.obj);
  }, []);

  useEffect(() => {
    void loadStatus();
    void loadInbounds();
    void HttpUtil.get<ProtocolSpec[]>('/panel/api/singbox/protocols', undefined, {
      silent: true,
    }).then((msg) => {
      if (msg.success && msg.obj) setProtocols(msg.obj);
    });
  }, [loadStatus, loadInbounds]);

  useEffect(() => {
    if (clientInbound) void loadClients(clientInbound.id);
  }, [clientInbound, loadClients]);

  const spec = useMemo(
    () => protocols.find((entry) => entry.name === draft?.protocol),
    [protocols, draft?.protocol],
  );

  const saveInbound = async () => {
    if (!draft) return;
    const payload = { ...draft, enable: true };
    const url = draft.id
      ? `/panel/api/singbox/inbounds/update/${draft.id}`
      : '/panel/api/singbox/inbounds/add';
    const msg = await HttpUtil.post<SingboxInboundView>(url, payload);
    if (msg.success) {
      setDraft(null);
      await loadInbounds();
      await loadStatus();
    }
  };

  const removeInbound = async (row: SingboxInboundView) => {
    const msg = await HttpUtil.post(`/panel/api/singbox/inbounds/del/${row.id}`);
    if (msg.success) await loadInbounds();
  };

  const toggleInbound = async (row: SingboxInboundView, enable: boolean) => {
    const msg = await HttpUtil.post(`/panel/api/singbox/inbounds/enable/${row.id}`, { enable });
    if (msg.success) await loadInbounds();
  };

  const saveClient = async () => {
    if (!clientDraft || !clientInbound) return;
    const url = clientDraft.id
      ? `/panel/api/singbox/clients/update/${clientDraft.id}`
      : '/panel/api/singbox/clients/add';
    const payload = { ...clientDraft, inboundId: clientInbound.id, enable: true };
    const msg = await HttpUtil.post<SingboxClient>(url, payload);
    if (msg.success) {
      setClientDraft(null);
      await loadClients(clientInbound.id);
    }
  };

  const columns: ColumnsType<SingboxInboundView> = [
    {
      title: t('pages.singbox.tag'),
      dataIndex: 'tag',
      render: (value: string) => <Typography.Text code>{value}</Typography.Text>,
    },
    { title: t('protocol'), dataIndex: 'protocol', render: (value: string) => <Tag>{value}</Tag> },
    {
      title: t('pages.singbox.listen'),
      render: (_, row) => `${row.listen || '0.0.0.0'}:${row.port}`,
    },
    {
      title: t('pages.singbox.frontDomain'),
      dataIndex: 'frontDomain',
      render: (value: string) => value || '—',
    },
    { title: t('clients'), dataIndex: 'clientCount' },
    {
      title: t('enable'),
      dataIndex: 'enable',
      render: (value: boolean, row) => (
        <Switch checked={value} onChange={(checked) => void toggleInbound(row, checked)} />
      ),
    },
    {
      title: t('more'),
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => setClientInbound(row)}>
            {t('clients')}
          </Button>
          <Button size="small" onClick={() => setDraft({ ...emptyDraft(), ...row })}>
            {t('edit')}
          </Button>
          <Button size="small" danger onClick={() => void removeInbound(row)}>
            {t('delete')}
          </Button>
        </Space>
      ),
    },
  ];

  const clientColumns: ColumnsType<SingboxClient> = [
    { title: t('pages.singbox.name'), dataIndex: 'name' },
    { title: t('pages.singbox.uuid'), dataIndex: 'uuid', render: (value: string) => value || '—' },
    {
      title: t('pages.singbox.password'),
      dataIndex: 'password',
      render: (value: string) => (value ? '••••' : '—'),
    },
    { title: t('enable'), dataIndex: 'enable', render: (value: boolean) => (value ? '✓' : '—') },
    {
      title: t('more'),
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => setClientDraft({ ...row })}>
            {t('edit')}
          </Button>
          <Button
            size="small"
            danger
            onClick={() =>
              void HttpUtil.post(`/panel/api/singbox/clients/del/${row.id}`).then(() => {
                if (clientInbound) void loadClients(clientInbound.id);
              })
            }
          >
            {t('delete')}
          </Button>
        </Space>
      ),
    },
  ];

  const generateRealityKeys = async () => {
    const msg = await HttpUtil.get<{ privateKey: string; publicKey: string }>(
      '/panel/api/singbox/reality-keypair',
      undefined,
      { silent: true },
    );
    const pair = msg?.success ? msg.obj : undefined;
    if (pair) {
      setRealityPublic(pair.publicKey);
      setDraft((current) => (current ? { ...current, realityPrivateKey: pair.privateKey } : current));
    }
  };

  const coreAction = async (action: 'restart' | 'stop') => {
    const msg = await HttpUtil.post(`/panel/api/ops/cores/sing-box/${action}`);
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
            <Tag color={status?.running ? 'green' : 'red'}>{status?.running ? 'Running' : 'Stopped'}</Tag>
            <Button size="small" onClick={() => void coreAction('restart')}>
              {t('pages.ops.restart')}
            </Button>
            <Button size="small" danger onClick={() => void coreAction('stop')}>
              {t('pages.ops.stop')}
            </Button>
          </Space>
          <Card
            title={t('menu.singbox')}
            extra={
              <Space>
                <Input
                  style={{ width: 130 }}
                  placeholder={t('pages.singbox.version')}
                  value={installVersion}
                  onChange={(event) => setInstallVersion(event.target.value)}
                />
                <Button
                  icon={<ReloadOutlined />}
                  onClick={() =>
                    void HttpUtil.post('/panel/api/singbox/install', {
                      version: installVersion,
                      force: false,
                    }).then(async () => {
                      await loadStatus();
                      await loadInbounds();
                    })
                  }
                >
                  {t('install')}
                </Button>
                <Button
                  icon={<SettingOutlined />}
                  onClick={() => void HttpUtil.post('/panel/api/singbox/apply').then(loadStatus)}
                >
                  {t('pages.singbox.apply')}
                </Button>
                <Button
                  onClick={() =>
                    void HttpUtil.get<string>('/panel/api/singbox/config', undefined, {
                      silent: true,
                    }).then((msg) => setConfigText(typeof msg.obj === 'string' ? msg.obj : ''))
                  }
                >
                  {t('pages.singbox.config')}
                </Button>
                <Button
                  onClick={() =>
                    void HttpUtil.get<string[]>('/panel/api/singbox/logs', undefined, {
                      silent: true,
                    }).then((msg) => setLogs(msg.obj ?? []))
                  }
                >
                  {t('pages.singbox.logs')}
                </Button>
              </Space>
            }
          >
            {status && (
              <Alert
                style={{ marginBottom: 16 }}
                type={status.running ? 'success' : 'warning'}
                showIcon
                message={
                  status.running
                    ? `${t('pages.singbox.running')} · ${status.version || 'sing-box'} · pid ${status.pid}`
                    : status.installed
                      ? t('pages.singbox.stopped')
                      : t('pages.singbox.notInstalled')
                }
                description={
                  <Space direction="vertical" size={0}>
                    <Typography.Text type="secondary">{status.configPath}</Typography.Text>
                    {status.lastError && <Typography.Text type="danger">{status.lastError}</Typography.Text>}
                  </Space>
                }
              />
            )}
            <Button
              type="primary"
              icon={<PlusOutlined />}
              style={{ marginBottom: 12 }}
              onClick={() => setDraft(emptyDraft())}
            >
              {t('pages.singbox.addInbound')}
            </Button>
            <Table rowKey="id" size="small" columns={columns} dataSource={inbounds} pagination={false} />
          </Card>
        </Layout.Content>
      </Layout>

      <Modal
        open={draft !== null}
        title={draft?.id ? t('edit') : t('pages.singbox.addInbound')}
        width={760}
        onCancel={() => setDraft(null)}
        onOk={() => void saveInbound()}
      >
        {draft && (
          <Space direction="vertical" style={{ width: '100%' }}>
            <Row gutter={12}>
              <Col span={8}>
                <Typography.Text>{t('protocol')}</Typography.Text>
                <Select
                  style={{ width: '100%' }}
                  value={draft.protocol}
                  options={protocols.map((entry) => ({ value: entry.name, label: entry.name }))}
                  onChange={(value) => {
                    const nextSpec = protocols.find((entry) => entry.name === value);
                    setDraft({
                      ...draft,
                      protocol: value,
                      network: nextSpec?.transports[0] ?? 'tcp',
                      security: nextSpec?.securities[0] ?? 'none',
                    });
                  }}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.tag')}</Typography.Text>
                <Space.Compact style={{ width: '100%' }}>
                  <Input
                    value={draft.tag}
                    onChange={(event) => setDraft({ ...draft, tag: event.target.value })}
                  />
                  <Button
                    icon={<SyncOutlined />}
                    title={t('pages.singbox.random')}
                    onClick={() => setDraft({ ...draft, tag: `sb-${randomHex(6)}` })}
                  />
                </Space.Compact>
              </Col>
              <Col span={4}>
                <Typography.Text>{t('pages.singbox.port')}</Typography.Text>
                <Space.Compact style={{ width: '100%' }}>
                  <InputNumber
                    style={{ width: '100%' }}
                    value={draft.port}
                    onChange={(value) => setDraft({ ...draft, port: Number(value ?? 0) })}
                  />
                  <Button
                    icon={<SyncOutlined />}
                    title={t('pages.singbox.random')}
                    onClick={() => setDraft({ ...draft, port: 20000 + Math.floor(Math.random() * 40000) })}
                  />
                </Space.Compact>
              </Col>
              <Col span={4}>
                <Typography.Text>{t('pages.singbox.listen')}</Typography.Text>
                <Input
                  value={draft.listen}
                  onChange={(event) => setDraft({ ...draft, listen: event.target.value })}
                />
              </Col>
            </Row>
            <Row gutter={12}>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.frontDomain')}</Typography.Text>
                <Input
                  value={draft.frontDomain}
                  onChange={(event) => setDraft({ ...draft, frontDomain: event.target.value })}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.security')}</Typography.Text>
                <Select
                  style={{ width: '100%' }}
                  value={draft.security}
                  options={(spec?.securities ?? ['none']).map((value) => ({ value, label: value }))}
                  onChange={(value) => setDraft({ ...draft, security: value })}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.network')}</Typography.Text>
                <Select
                  style={{ width: '100%' }}
                  value={draft.network}
                  options={(spec?.transports ?? ['tcp']).map((value) => ({ value, label: value }))}
                  onChange={(value) => setDraft({ ...draft, network: value })}
                />
              </Col>
            </Row>
            <Row gutter={12}>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.sni')}</Typography.Text>
                <Space.Compact style={{ width: '100%' }}>
                  <Input
                    value={draft.sni}
                    onChange={(event) => setDraft({ ...draft, sni: event.target.value })}
                  />
                  <Button
                    icon={<SyncOutlined />}
                    title={t('pages.singbox.random')}
                    onClick={() => setDraft({ ...draft, sni: `${randomHex(8)}.com` })}
                  />
                </Space.Compact>
              </Col>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.certFile')}</Typography.Text>
                <Input
                  placeholder={status?.panelCertFile ?? ''}
                  value={draft.certFile}
                  onChange={(event) => setDraft({ ...draft, certFile: event.target.value })}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.keyFile')}</Typography.Text>
                <Input
                  placeholder={status?.panelKeyFile ?? ''}
                  value={draft.keyFile}
                  onChange={(event) => setDraft({ ...draft, keyFile: event.target.value })}
                />
              </Col>
            </Row>
            <Row gutter={12}>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.alpn')}</Typography.Text>
                <Select
                  mode="multiple"
                  style={{ width: '100%' }}
                  placeholder="h3, h2, http/1.1"
                  value={draft.alpn ? draft.alpn.split(',').map((item) => item.trim()).filter(Boolean) : []}
                  options={['h3', 'h2', 'http/1.1'].map((value) => ({ value, label: value }))}
                  onChange={(values) => setDraft({ ...draft, alpn: values.join(',') })}
                />
              </Col>
              <Col span={16}>
                <Typography.Text type="secondary">{t('pages.singbox.tlsHint')}</Typography.Text>
                <div style={{ marginTop: 4 }}>
                  <Button
                    size="small"
                    onClick={() =>
                      setDraft({
                        ...draft,
                        certFile: status?.panelCertFile ?? '',
                        keyFile: status?.panelKeyFile ?? '',
                      })
                    }
                  >
                    {t('pages.singbox.usePanelCert')}
                  </Button>
                </div>
              </Col>
            </Row>
            {draft.security === 'reality' && (
              <>
                <Row gutter={12}>
                  <Col span={8}>
                    <Typography.Text>{t('pages.singbox.realityDest')}</Typography.Text>
                    <Input
                      value={draft.realityDest}
                      onChange={(event) => setDraft({ ...draft, realityDest: event.target.value })}
                    />
                  </Col>
                  <Col span={8}>
                    <Typography.Text>{t('pages.singbox.realityPrivateKey')}</Typography.Text>
                    <Space.Compact style={{ width: '100%' }}>
                      <Input
                        value={draft.realityPrivateKey}
                        onChange={(event) =>
                          setDraft({ ...draft, realityPrivateKey: event.target.value })
                        }
                      />
                      <Button
                        icon={<SyncOutlined />}
                        title={t('pages.singbox.generateKeys')}
                        onClick={() => void generateRealityKeys()}
                      />
                    </Space.Compact>
                  </Col>
                  <Col span={8}>
                    <Typography.Text>{t('pages.singbox.realityShortIds')}</Typography.Text>
                    <Space.Compact style={{ width: '100%' }}>
                      <Input
                        value={draft.realityShortIds}
                        onChange={(event) =>
                          setDraft({ ...draft, realityShortIds: event.target.value })
                        }
                      />
                      <Button
                        icon={<SyncOutlined />}
                        title={t('pages.singbox.random')}
                        onClick={() => setDraft({ ...draft, realityShortIds: randomHex(16) })}
                      />
                    </Space.Compact>
                  </Col>
                </Row>
                <Row gutter={12}>
                  <Col span={8}>
                    <Typography.Text>{t('pages.singbox.realityPublicKey')}</Typography.Text>
                    <Input readOnly value={realityPublic} placeholder={t('pages.singbox.generateKeys')} />
                  </Col>
                </Row>
              </>
            )}
            <Row gutter={12}>
              <Col span={8}>
                <Typography.Text>{t('pages.singbox.password')}</Typography.Text>
                <Input
                  value={draft.password}
                  onChange={(event) => setDraft({ ...draft, password: event.target.value })}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('path')}</Typography.Text>
                <Input
                  value={draft.path}
                  onChange={(event) => setDraft({ ...draft, path: event.target.value })}
                />
              </Col>
              <Col span={8}>
                <Typography.Text>{t('host')}</Typography.Text>
                <Input
                  value={draft.hostHeader}
                  onChange={(event) => setDraft({ ...draft, hostHeader: event.target.value })}
                />
              </Col>
            </Row>
            <Typography.Text type="secondary">{t('pages.singbox.settingsJson')}</Typography.Text>
            <Input.TextArea
              rows={4}
              value={draft.settings}
              onChange={(event) => setDraft({ ...draft, settings: event.target.value })}
            />
          </Space>
        )}
      </Modal>

      <Modal
        open={clientInbound !== null}
        title={`${t('clients')} · ${clientInbound?.tag ?? ''}`}
        width={820}
        footer={null}
        onCancel={() => setClientInbound(null)}
      >
        <Space style={{ marginBottom: 12 }}>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setClientDraft({ name: '', uuid: '', password: '', flow: '', subId: '' })}
          >
            {t('add')}
          </Button>
        </Space>
        <Table rowKey="id" size="small" columns={clientColumns} dataSource={clients} pagination={false} />
      </Modal>

      <Modal
        open={clientDraft !== null}
        title={clientDraft?.id ? t('edit') : t('add')}
        onCancel={() => setClientDraft(null)}
        onOk={() => void saveClient()}
      >
        {clientDraft && (
          <Space direction="vertical" style={{ width: '100%' }}>
            <Input
              placeholder={t('pages.singbox.name')}
              value={clientDraft.name}
              onChange={(event) => setClientDraft({ ...clientDraft, name: event.target.value })}
            />
            <Input
              placeholder={t('pages.singbox.uuid')}
              value={clientDraft.uuid}
              onChange={(event) => setClientDraft({ ...clientDraft, uuid: event.target.value })}
            />
            <Input.Password
              placeholder={t('pages.singbox.password')}
              value={clientDraft.password}
              onChange={(event) => setClientDraft({ ...clientDraft, password: event.target.value })}
            />
            <Input
              placeholder={t('pages.singbox.flow')}
              value={clientDraft.flow}
              onChange={(event) => setClientDraft({ ...clientDraft, flow: event.target.value })}
            />
            <Input
              placeholder={t('pages.singbox.subId')}
              value={clientDraft.subId}
              onChange={(event) => setClientDraft({ ...clientDraft, subId: event.target.value })}
            />
          </Space>
        )}
      </Modal>

      <Modal
        open={configText !== null}
        width={900}
        title={t('pages.singbox.config')}
        footer={null}
        onCancel={() => setConfigText(null)}
      >
        <Input.TextArea rows={24} value={configText ?? ''} readOnly />
      </Modal>

      <Modal
        open={logs !== null}
        width={900}
        title={t('pages.singbox.logs')}
        footer={null}
        onCancel={() => setLogs(null)}
      >
        <Input.TextArea rows={24} value={(logs ?? []).join('\n')} readOnly />
      </Modal>
    </ConfigProvider>
  );
}
