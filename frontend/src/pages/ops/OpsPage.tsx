import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  ConfigProvider,
  Input,
  Layout,
  Popconfirm,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd';
import { useTheme } from '@/hooks/useTheme';
import AppSidebar from '@/layouts/AppSidebar';
import { HttpUtil } from '@/utils';

interface OpsCore {
  name: string;
  state: string;
  version: string;
  detail: string;
}
interface OpsPort {
  owner: string;
  label: string;
  listen: string;
  port: number;
  conflict: boolean;
}
interface OpsCert {
  owner: string;
  path: string;
  subject: string;
  issuer: string;
  notAfter: string;
  days: number;
  error: string;
}
interface OpsCheck {
  level: string;
  title: string;
  detail: string;
}
interface OpsSnapshot {
  name: string;
  size: number;
  createdAt: number;
}
interface OpsAudit {
  id: number;
  at: number;
  actor: string;
  action: string;
  detail: string;
}
interface OpsTopology {
  domain: string;
  backend: string;
  kind: string;
  enabled: boolean;
}

const stateColor = (state: string) =>
  state === 'running' ? 'green' : state === 'stopped' ? 'red' : 'default';
const levelType = (level: string) =>
  level === 'error' ? 'error' : level === 'warn' ? 'warning' : 'success';

export default function OpsPage() {
  const { t } = useTranslation();
  const { antdThemeConfig } = useTheme();
  const [cores, setCores] = useState<OpsCore[]>([]);
  const [ports, setPorts] = useState<OpsPort[]>([]);
  const [certs, setCerts] = useState<OpsCert[]>([]);
  const [checks, setChecks] = useState<OpsCheck[]>([]);
  const [snapshots, setSnapshots] = useState<OpsSnapshot[]>([]);
  const [audit, setAudit] = useState<OpsAudit[]>([]);
  const [topology, setTopology] = useState<OpsTopology[]>([]);
  const [webhook, setWebhook] = useState('');
  const [service, setService] = useState('panel');
  const [logLines, setLogLines] = useState('');
  const [loading, setLoading] = useState(false);

  const get = useCallback(
    async <T,>(url: string): Promise<T | undefined> => {
      const msg = await HttpUtil.get<T>(url, undefined, { silent: true });
      return msg?.success ? (msg.obj as T) : undefined;
    },
    [],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setCores((await get<OpsCore[]>('/panel/api/ops/cores')) ?? []);
      setPorts((await get<OpsPort[]>('/panel/api/ops/ports')) ?? []);
      setCerts((await get<OpsCert[]>('/panel/api/ops/certs')) ?? []);
      setChecks((await get<OpsCheck[]>('/panel/api/ops/doctor')) ?? []);
      setSnapshots((await get<OpsSnapshot[]>('/panel/api/ops/snapshots')) ?? []);
      setAudit((await get<OpsAudit[]>('/panel/api/ops/audit?limit=200')) ?? []);
      setTopology((await get<OpsTopology[]>('/panel/api/ops/topology')) ?? []);
      const alerts = await get<{ webhook: string }>('/panel/api/ops/alerts');
      setWebhook(alerts?.webhook ?? '');
    } finally {
      setLoading(false);
    }
  }, [get]);

  useEffect(() => {
    void load();
  }, [load]);

  const restart = async (name: string) => {
    const msg = await HttpUtil.post(`/panel/api/ops/cores/${name}/restart`);
    if (msg?.success) message.success(t('pages.ops.restarted'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
    await load();
  };

  const loadLogs = async () => {
    const msg = await HttpUtil.get<string[]>(
      `/panel/api/ops/logs?service=${service}&lines=300`,
      undefined,
      { silent: true },
    );
    setLogLines((msg?.obj ?? []).join('\n'));
  };

  const createSnapshot = async () => {
    const msg = await HttpUtil.post('/panel/api/ops/snapshots');
    if (msg?.success) message.success(t('pages.ops.snapshotCreated'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
    await load();
  };

  const snapshotAction = async (path: string) => {
    const msg = await HttpUtil.post(path);
    if (msg?.success) message.success(t('pages.ops.actionDone'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
    await load();
  };

  const saveWebhook = async () => {
    const msg = await HttpUtil.post('/panel/api/ops/alerts', { webhook });
    if (msg?.success) message.success(t('pages.ops.saved'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
  };

  const testWebhook = async () => {
    const msg = await HttpUtil.post('/panel/api/ops/alerts/test');
    if (msg?.success) message.success(t('pages.ops.alertSent'));
    else message.error(msg?.msg ?? t('pages.ops.actionFailed'));
  };

  const coresTab = (
    <Table
      size="small"
      rowKey="name"
      loading={loading}
      dataSource={cores}
      pagination={false}
      columns={[
        { title: t('pages.ops.coreName'), dataIndex: 'name' },
        {
          title: t('pages.ops.state'),
          dataIndex: 'state',
          render: (state: string) => <Tag color={stateColor(state)}>{state}</Tag>,
        },
        { title: t('pages.ops.version'), dataIndex: 'version' },
        { title: t('pages.ops.detail'), dataIndex: 'detail' },
        {
          title: '',
          key: 'action',
          render: (_: unknown, row: OpsCore) => (
            <Button
              size="small"
              disabled={row.name === 'panel'}
              onClick={() => void restart(row.name)}
            >
              {t('pages.ops.restart')}
            </Button>
          ),
        },
      ]}
    />
  );

  const portsTab = (
    <Table
      size="small"
      rowKey={(row) => `${row.owner}-${row.label}-${row.port}`}
      dataSource={ports}
      pagination={false}
      columns={[
        { title: t('pages.ops.owner'), dataIndex: 'owner' },
        { title: t('pages.ops.label'), dataIndex: 'label' },
        { title: t('pages.ops.listen'), dataIndex: 'listen' },
        { title: t('pages.ops.port'), dataIndex: 'port' },
        {
          title: '',
          dataIndex: 'conflict',
          render: (conflict: boolean) =>
            conflict ? <Tag color="red">{t('pages.ops.conflict')}</Tag> : null,
        },
      ]}
    />
  );

  const certsTab = (
    <Table
      size="small"
      rowKey="path"
      dataSource={certs}
      pagination={false}
      columns={[
        { title: t('pages.ops.owner'), dataIndex: 'owner' },
        { title: t('pages.ops.subject'), dataIndex: 'subject' },
        { title: t('pages.ops.issuer'), dataIndex: 'issuer' },
        { title: t('pages.ops.notAfter'), dataIndex: 'notAfter' },
        {
          title: t('pages.ops.days'),
          dataIndex: 'days',
          render: (days: number, row: OpsCert) =>
            row.error ? <Tag color="red">{row.error}</Tag> : <Tag color={days < 30 ? 'orange' : 'green'}>{days}</Tag>,
        },
        { title: t('pages.ops.path'), dataIndex: 'path' },
      ]}
    />
  );

  const logsTab = (
    <Space direction="vertical" style={{ width: '100%' }}>
      <Space>
        <Select
          value={service}
          style={{ width: 160 }}
          onChange={setService}
          options={['panel', 'xray', 'sing-box', 'nginx'].map((value) => ({ value }))}
        />
        <Button onClick={() => void loadLogs()}>{t('pages.ops.refresh')}</Button>
      </Space>
      <Input.TextArea value={logLines} readOnly rows={18} style={{ fontFamily: 'monospace' }} />
    </Space>
  );

  const doctorTab = (
    <Space direction="vertical" style={{ width: '100%' }}>
      <Button onClick={() => void load()}>{t('pages.ops.runCheck')}</Button>
      {checks.map((check) => (
        <Alert
          key={`${check.level}-${check.title}`}
          type={levelType(check.level)}
          showIcon
          message={check.title}
          description={check.detail}
        />
      ))}
    </Space>
  );

  const snapshotsTab = (
    <Space direction="vertical" style={{ width: '100%' }}>
      <Button type="primary" onClick={() => void createSnapshot()}>
        {t('pages.ops.createSnapshot')}
      </Button>
      <Table
        size="small"
        rowKey="name"
        dataSource={snapshots}
        pagination={false}
        columns={[
          { title: t('pages.ops.name'), dataIndex: 'name' },
          {
            title: t('pages.ops.createdAt'),
            dataIndex: 'createdAt',
            render: (value: number) => new Date(value).toLocaleString(),
          },
          { title: t('pages.ops.size'), dataIndex: 'size' },
          {
            title: '',
            key: 'actions',
            render: (_: unknown, row: OpsSnapshot) => (
              <Space>
                <Popconfirm
                  title={t('pages.ops.confirmRestore')}
                  onConfirm={() =>
                    void snapshotAction(`/panel/api/ops/snapshots/restore/${row.name}`)
                  }
                >
                  <Button size="small">{t('pages.ops.restore')}</Button>
                </Popconfirm>
                <Button
                  size="small"
                  onClick={() => window.open(`/panel/api/ops/snapshots/${row.name}/download`)}
                >
                  {t('pages.ops.download')}
                </Button>
                <Popconfirm
                  title={t('pages.ops.confirmDelete')}
                  onConfirm={() =>
                    void snapshotAction(`/panel/api/ops/snapshots/${row.name}`)
                  }
                >
                  <Button size="small" danger>
                    {t('pages.ops.delete')}
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />
    </Space>
  );

  const auditTab = (
    <Table
      size="small"
      rowKey="id"
      dataSource={audit}
      pagination={{ pageSize: 30 }}
      columns={[
        {
          title: t('pages.ops.createdAt'),
          dataIndex: 'at',
          render: (value: number) => new Date(value).toLocaleString(),
        },
        { title: t('pages.ops.actor'), dataIndex: 'actor' },
        { title: t('pages.ops.action'), dataIndex: 'action' },
        { title: t('pages.ops.detail'), dataIndex: 'detail' },
      ]}
    />
  );

  const alertsTab = (
    <Space direction="vertical" style={{ width: '100%', maxWidth: 640 }}>
      <Typography.Text>{t('pages.ops.webhookHint')}</Typography.Text>
      <Space.Compact style={{ width: '100%' }}>
        <Input
          value={webhook}
          onChange={(event) => setWebhook(event.target.value)}
          placeholder="https://example.com/webhook"
        />
        <Button onClick={() => void saveWebhook()}>{t('pages.ops.save')}</Button>
      </Space.Compact>
      <Button onClick={() => void testWebhook()}>{t('pages.ops.testWebhook')}</Button>
    </Space>
  );

  const topologyTab = (
    <Table
      size="small"
      rowKey="domain"
      dataSource={topology}
      pagination={false}
      columns={[
        { title: t('pages.ops.domain'), dataIndex: 'domain' },
        { title: t('pages.ops.backend'), dataIndex: 'backend' },
        { title: t('pages.ops.kind'), dataIndex: 'kind' },
        {
          title: t('pages.ops.enabled'),
          dataIndex: 'enabled',
          render: (enabled: boolean) =>
            enabled ? <Tag color="green">on</Tag> : <Tag>off</Tag>,
        },
      ]}
    />
  );

  return (
    <ConfigProvider theme={antdThemeConfig}>
      <Layout style={{ minHeight: '100vh' }}>
        <AppSidebar />
        <Layout.Content style={{ padding: 16 }}>
          <Typography.Title level={4}>{t('pages.ops.title')}</Typography.Title>
          <Tabs
            items={[
              { key: 'cores', label: t('pages.ops.tabCores'), children: coresTab },
              { key: 'ports', label: t('pages.ops.tabPorts'), children: portsTab },
              { key: 'certs', label: t('pages.ops.tabCerts'), children: certsTab },
              { key: 'logs', label: t('pages.ops.tabLogs'), children: logsTab },
              { key: 'doctor', label: t('pages.ops.tabDoctor'), children: doctorTab },
              { key: 'snapshots', label: t('pages.ops.tabSnapshots'), children: snapshotsTab },
              { key: 'audit', label: t('pages.ops.tabAudit'), children: auditTab },
              { key: 'alerts', label: t('pages.ops.tabAlerts'), children: alertsTab },
              { key: 'topology', label: t('pages.ops.tabTopology'), children: topologyTab },
            ]}
          />
        </Layout.Content>
      </Layout>
    </ConfigProvider>
  );
}
