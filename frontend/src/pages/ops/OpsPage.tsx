import { useCallback, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Col,
  ConfigProvider,
  Input,
  InputNumber,
  Layout,
  Result,
  Row,
  Select,
  Space,
  Spin,
  Switch,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd';
import {
  ApartmentOutlined,
  AuditOutlined,
  BellOutlined,
  CameraOutlined,
  DownloadOutlined,
  CloudServerOutlined,
  DashboardOutlined,
  FileTextOutlined,
  SafetyCertificateOutlined,
  SyncOutlined,
  QuestionCircleOutlined,
  ToolOutlined,
} from '@ant-design/icons';
import { useTheme } from '@/hooks/useTheme';
import AppSidebar from '@/layouts/AppSidebar';
import { HttpUtil } from '@/utils';
import { withBasePath } from '@/api/http-init';
import { coreVersion } from '@/lib/coreVersion';
import { usePendingAction } from '@/hooks/usePendingAction';
import { groupLogTones } from './logLevel';
import type { OpsLogTone } from './logLevel';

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
interface OpsRetention {
  auditDays: number;
  snapshotKeep: number;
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

const levelType = (level: string) =>
  level === 'error' ? 'error' : level === 'warn' ? 'warning' : 'success';

function OpsRow({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description?: string;
  children?: ReactNode;
}) {
  return (
    <div
      style={{
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        gap: 16,
        padding: '14px 0',
        borderBottom: '1px solid var(--ant-color-border-secondary)',
      }}
    >
      <div style={{ maxWidth: '62%' }}>
        <Typography.Text strong>{title}</Typography.Text>
        {description ? (
          <div>
            <Typography.Text type="secondary">{description}</Typography.Text>
          </div>
        ) : null}
      </div>
      <div style={{ minWidth: 220, display: 'flex', justifyContent: 'flex-end' }}>{children}</div>
    </div>
  );
}

const coreDisplayName = (name: string): string => {
  if (name === 'xray') return 'Xray';
  if (name === 'sing-box') return 'Sing-box';
  if (name === 'nginx') return 'Nginx';
  return name;
};

export default function OpsPage() {
  const { t } = useTranslation();
  const { antdThemeConfig } = useTheme();
  const [cores, setCores] = useState<OpsCore[]>([]);
  const [ports, setPorts] = useState<OpsPort[]>([]);
  const [certs, setCerts] = useState<OpsCert[]>([]);
  const [checks, setChecks] = useState<OpsCheck[]>([]);
  const [snapshots, setSnapshots] = useState<OpsSnapshot[]>([]);
  const [audit, setAudit] = useState<OpsAudit[]>([]);
  const [retention, setRetention] = useState<OpsRetention>({ auditDays: 90, snapshotKeep: 20 });
  const [topology, setTopology] = useState<OpsTopology[]>([]);
  const [webhook, setWebhook] = useState('');
  const [monitor, setMonitor] = useState('');
  const [service, setService] = useState('panel');
  const [logLines, setLogLines] = useState('');
  const [logLevel, setLogLevel] = useState('all');
  const [logCount, setLogCount] = useState(100);
  const [autoUpdate, setAutoUpdate] = useState(true);
  const [activeTab, setActiveTab] = useState('cores');
  const [certDomain, setCertDomain] = useState('');
  const [certEmail, setCertEmail] = useState('');
  const [certWebroot, setCertWebroot] = useState('/var/www/html');
  const [certStaging, setCertStaging] = useState(false);
  const [certStandalone, setCertStandalone] = useState(true);
  const [certMode, setCertMode] = useState('http');
  const [certCfToken, setCertCfToken] = useState('');
  const [certCfAccount, setCertCfAccount] = useState('');
  const [certOutput, setCertOutput] = useState('');
  const [certIssuing, setCertIssuing] = useState(false);
  const [certRenewEnabled, setCertRenewEnabled] = useState(false);
  const [certRenewTime, setCertRenewTime] = useState('04:00');
  const [certRenewError, setCertRenewError] = useState('');
  const [certRenewAt, setCertRenewAt] = useState('');
  const [certRenewOK, setCertRenewOK] = useState(false);
  const [certNotice, setCertNotice] = useState<{
    level: 'success' | 'warning' | 'error';
    text: string;
  } | null>(null);
  const [fetched, setFetched] = useState(false);
  const [loadFailed, setLoadFailed] = useState(false);
  const { pending, busy, run, actionState } = usePendingAction();
  const [messageApi, messageContextHolder] = message.useMessage();

  const get = useCallback(async <T,>(url: string): Promise<T | undefined> => {
    const msg = await HttpUtil.get<T>(url, undefined, { silent: true });
    return msg?.success ? (msg.obj as T) : undefined;
  }, []);

  const load = useCallback(async () => {
    const [
      coresData,
      portsData,
      certsData,
      checksData,
      snapshotsData,
      auditData,
      retentionData,
      topologyData,
      alertData,
    ] = await Promise.all([
      get<OpsCore[]>('/panel/api/ops/cores'),
      get<OpsPort[]>('/panel/api/ops/ports'),
      get<OpsCert[]>('/panel/api/ops/certs'),
      get<OpsCheck[]>('/panel/api/ops/doctor'),
      get<OpsSnapshot[]>('/panel/api/ops/snapshots'),
      get<OpsAudit[]>('/panel/api/ops/audit?limit=200'),
      get<OpsRetention>('/panel/api/ops/retention'),
      get<OpsTopology[]>('/panel/api/ops/topology'),
      get<{ webhook: string; monitor: string }>('/panel/api/ops/alerts'),
    ]);
    setCores(coresData ?? []);
    setPorts(portsData ?? []);
    setCerts(certsData ?? []);
    setChecks(checksData ?? []);
    setSnapshots(snapshotsData ?? []);
    setAudit(auditData ?? []);
    if (retentionData) setRetention(retentionData);
    setTopology(topologyData ?? []);
    setWebhook(alertData?.webhook ?? '');
    setMonitor(alertData?.monitor ?? '');
    setLoadFailed(
      coresData === undefined ||
        portsData === undefined ||
        certsData === undefined ||
        checksData === undefined ||
        snapshotsData === undefined ||
        auditData === undefined ||
        retentionData === undefined ||
        topologyData === undefined ||
        alertData === undefined,
    );
    setFetched(true);
  }, [get]);

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- page data loads asynchronously
    void load();
  }, [load]);

  useEffect(() => {
    void HttpUtil.get<{ enabled: boolean; time: string }>(
      '/panel/api/ops/cert/schedule',
      undefined,
      { silent: true },
    ).then((msg) => {
      if (msg.success && msg.obj) {
        setCertRenewEnabled(msg.obj.enabled);
        setCertRenewTime(msg.obj.time || '16:00');
      }
    });
  }, []);

  useEffect(() => {
    void HttpUtil.get<{
      domain: string;
      email: string;
      mode: string;
      cfToken: string;
      cfAccount: string;
      standalone: boolean;
    }>('/panel/api/ops/cert/config', undefined, { silent: true }).then((msg) => {
      if (msg.success && msg.obj) {
        setCertDomain(msg.obj.domain);
        setCertEmail(msg.obj.email);
        setCertMode(msg.obj.mode || 'http');
        setCertCfToken(msg.obj.cfToken || '');
        setCertCfAccount(msg.obj.cfAccount || '');
        setCertStandalone(Boolean(msg.obj.standalone));
      }
    });
  }, []);

  const saveCertConfig = async () => {
    const msg = await HttpUtil.post(
      '/panel/api/ops/cert/config',
      {
        domain: certDomain,
        email: certEmail,
        mode: certMode,
        cfToken: certCfToken,
        cfAccount: certCfAccount,
        standalone: certStandalone,
      },
      { silent: true },
    );
    if (msg.success) {
      messageApi.success(t('pages.ops.actionDone'));
    } else {
      messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
    }
  };

  const saveCertSchedule = async (enabled: boolean, at: string) => {
    const msg = await HttpUtil.post(
      '/panel/api/ops/cert/schedule',
      { enabled, time: at },
      { silent: true },
    );
    if (msg.success) {
      messageApi.success(t('pages.ops.actionDone'));
      void HttpUtil.get<{ lastOk: boolean; lastAt: string; lastError: string }>(
        '/panel/api/ops/cert/schedule',
        undefined,
        { silent: true },
      ).then((state) => {
        if (state.success && state.obj) {
          setCertRenewOK(state.obj.lastOk);
          setCertRenewAt(state.obj.lastAt);
          setCertRenewError(state.obj.lastError);
        }
      });
    } else {
      messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
    }
  };

  useEffect(() => {
    void HttpUtil.get<{ webroot: string }>('/panel/api/ops/cert/webroot', undefined, {
      silent: true,
    }).then((msg) => {
      if (msg.success && msg.obj?.webroot) setCertWebroot(msg.obj.webroot);
    });
  }, []);

  const coreAction = async (name: string, action: 'restart' | 'stop') => {
    await run(`${action}-${name}`, async () => {
      const msg = await HttpUtil.post(`/panel/api/ops/cores/${name}/${action}`);
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await load();
    });
  };

  const loadLogs = useCallback(async () => {
    const msg = await HttpUtil.get<string[]>(
      `/panel/api/ops/logs?service=${service}&lines=${logCount}`,
      undefined,
      { silent: true },
    );
    setLogLines((msg?.obj ?? []).join('\n'));
  }, [service, logCount]);

  useEffect(() => {
    if (activeTab !== 'logs') return;
    // oxlint-disable-next-line react/set-state-in-effect -- log polling fetches asynchronously
    void loadLogs();
    if (!autoUpdate) return;
    const timer = window.setInterval(() => {
      void loadLogs();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [activeTab, autoUpdate, loadLogs]);

  useEffect(() => {
    const textarea = document.getElementById('ops-logs') as HTMLElement | null;
    if (textarea) textarea.scrollTop = textarea.scrollHeight;
  }, [logLines]);

  const createSnapshot = async () => {
    await run('snapshot-create', async () => {
      const msg = await HttpUtil.post('/panel/api/ops/snapshots');
      if (msg?.success) messageApi.success(t('pages.ops.snapshotCreated'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await load();
    });
  };

  const restoreSnapshot = async (name: string) => {
    await run(`snapshot-restore-${name}`, async () => {
      const msg = await HttpUtil.post(`/panel/api/ops/snapshots/restore/${name}`);
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await load();
    });
  };

  const deleteSnapshot = async (name: string) => {
    await run(`snapshot-delete-${name}`, async () => {
      const msg = await HttpUtil.delete(`/panel/api/ops/snapshots/${name}`);
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await load();
    });
  };

  const saveWebhook = async () => {
    await run('webhook-save', async () => {
      const msg = await HttpUtil.post('/panel/api/ops/alerts', { webhook, monitor });
      if (msg?.success) messageApi.success(t('pages.ops.saved'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
    });
  };

  const testWebhook = async () => {
    await run('webhook-test', async () => {
      const msg = await HttpUtil.post('/panel/api/ops/alerts/test');
      if (msg?.success) messageApi.success(t('pages.ops.alertSent'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
    });
  };

  const coresBody = cores.map((core) => (
    <OpsRow key={core.name} title={core.name} description={`${core.version} ${core.detail}`.trim()}>
      <Space>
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
              background: core.state === 'running' ? '#52c41a' : '#ff4d4f',
            }}
          />
          {coreDisplayName(core.name)} · {t('pages.ops.runningState')}
          {coreVersion(core.version) ? ` v${coreVersion(core.version)}` : ''}
        </span>
        <Button
          loading={pending === `restart-${core.name}`}
          disabled={core.name === 'panel' || (busy && pending !== `restart-${core.name}`)}
          onClick={() => void coreAction(core.name, 'restart')}
        >
          {t('pages.ops.restart')}
        </Button>
        <Button
          danger
          loading={pending === `stop-${core.name}`}
          disabled={core.name === 'panel' || (busy && pending !== `stop-${core.name}`)}
          onClick={() => void coreAction(core.name, 'stop')}
        >
          {t('pages.ops.stop')}
        </Button>
      </Space>
    </OpsRow>
  ));

  const portOwners = ['nginx', 'xray', 'sing-box', 'panel', 'other'];
  const portGroups = ports.reduce<Record<string, OpsPort[]>>((acc, port) => {
    (acc[port.owner] ??= []).push(port);
    return acc;
  }, {});

  const portsBody = (
    <Row gutter={[16, 16]}>
      {portOwners.map((owner) => {
        const entries = portGroups[owner] ?? [];
        return (
          <Col key={owner} xs={24} md={12} xl={8}>
            <Card
              title={
                <Space>
                  <span>{coreDisplayName(owner)}</span>
                  <Tag>{entries.length}</Tag>
                </Space>
              }
              styles={{ body: { padding: entries.length === 0 ? 12 : '4px 12px' } }}
            >
              {entries.length === 0 ? (
                <Typography.Text type="secondary">{t('pages.ops.noPorts')}</Typography.Text>
              ) : (
                entries.map((port) => (
                  <div
                    key={`${port.owner}-${port.label}-${port.port}`}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 8,
                      padding: '6px 0',
                      borderBottom: '1px solid var(--ant-color-border)',
                    }}
                  >
                    <span style={{ minWidth: 56 }}>{port.port}</span>
                    <span style={{ flex: 1 }}>{port.label}</span>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {port.listen}
                    </Typography.Text>
                    {port.conflict ? (
                      <Tag color="red">{t('pages.ops.conflict')}</Tag>
                    ) : (
                      <Tag color="green">OK</Tag>
                    )}
                  </div>
                ))
              )}
            </Card>
          </Col>
        );
      })}
    </Row>
  );

  const explainCertError = (raw: string): { level: 'warning' | 'error'; text: string } => {
    const lower = raw.toLowerCase();
    if (lower.includes('acme.sh is not installed') || lower.includes('curl')) {
      return { level: 'error', text: t('pages.ops.certNoAcme') };
    }
    if (lower.includes('invalid domain')) {
      return { level: 'error', text: t('pages.ops.certInvalidDomain') };
    }
    if (
      lower.includes('acme.sh failed') ||
      lower.includes('deadline') ||
      lower.includes('timeout')
    ) {
      return { level: 'warning', text: t('pages.ops.certValidationFailed') };
    }
    return { level: 'error', text: raw || t('pages.ops.actionFailed') };
  };

  const pollCertStatus = async () => {
    const status = await HttpUtil.get<{ running: boolean; output: string; error: string }>(
      '/panel/api/ops/cert/status',
      undefined,
      { silent: true },
    );
    if (!status.success || !status.obj) {
      setCertIssuing(false);
      setCertNotice(explainCertError(status.msg ?? ''));
      return;
    }
    if (status.obj.running) {
      window.setTimeout(() => void pollCertStatus(), 2000);
      return;
    }
    setCertIssuing(false);
    setCertOutput(status.obj.output ?? '');
    if (status.obj.error) {
      setCertNotice(explainCertError(status.obj.error));
    } else {
      setCertNotice({
        level: certStaging ? 'warning' : 'success',
        text: certStaging ? t('pages.ops.certStagingOk') : t('pages.ops.certOk'),
      });
    }
    await load();
  };

  const issueCertificate = async () => {
    setCertIssuing(true);
    setCertNotice(null);
    const msg = await HttpUtil.post(
      '/panel/api/ops/cert/issue',
      {
        domain: certDomain,
        email: certEmail,
        webroot: certStandalone ? '' : certWebroot,
        staging: certStaging,
        mode: certMode,
        cfToken: certCfToken,
        cfAccount: certCfAccount,
      },
      { silent: true },
    );
    if (!msg?.success) {
      const mapped = explainCertError(msg?.msg ?? '');
      setCertIssuing(false);
      setCertNotice(mapped);
      messageApi.error(mapped.text);
      return;
    }
    window.setTimeout(() => void pollCertStatus(), 1500);
  };

  const certFormBody = (
    <>
      <OpsRow title={t('pages.ops.certDomain')}>
        <Input
          aria-label={t('pages.ops.certDomain')}
          style={{ width: 320 }}
          value={certDomain}
          onChange={(event) => setCertDomain(event.target.value)}
          placeholder="example.com"
        />
      </OpsRow>
      <OpsRow title={t('pages.ops.certEmail')}>
        <Input
          aria-label={t('pages.ops.certEmail')}
          style={{ width: 320 }}
          value={certEmail}
          onChange={(event) => setCertEmail(event.target.value)}
          placeholder="admin@example.com"
        />
      </OpsRow>
      <OpsRow title="验证方式">
        <Select
          aria-label="验证方式"
          style={{ width: 320 }}
          value={certMode}
          onChange={(value) => {
            setCertMode(value);
            setCertStandalone(value !== 'dns');
          }}
          options={[
            { value: 'http', label: 'HTTP-01（80 端口 / webroot）' },
            { value: 'dns', label: 'DNS（Cloudflare Token）' },
          ]}
        />
      </OpsRow>
      {certMode === 'dns' ? (
        <>
          <OpsRow
            title="Cloudflare API Token"
            description="需要 Zone.DNS 编辑权限，仅用于签发与续签。"
          >
            <Input.Password
              aria-label="Cloudflare API Token"
              style={{ width: 420 }}
              value={certCfToken}
              onChange={(event) => setCertCfToken(event.target.value)}
              placeholder="粘贴 API Token"
            />
          </OpsRow>
          <OpsRow title="Cloudflare Account ID">
            <Input
              aria-label="Cloudflare Account ID"
              style={{ width: 420 }}
              value={certCfAccount}
              onChange={(event) => setCertCfAccount(event.target.value)}
              placeholder="可选，建议填写"
            />
          </OpsRow>
        </>
      ) : null}
      <OpsRow
        title={t('pages.ops.certWebroot')}
        description={
          certStandalone ? t('pages.ops.certWebrootStandaloneHint') : t('pages.ops.certWebrootHint')
        }
      >
        <Input
          aria-label={t('pages.ops.certWebroot')}
          style={{ width: 320 }}
          value={certWebroot}
          disabled={certStandalone}
          onChange={(event) => setCertWebroot(event.target.value)}
          placeholder="/var/www/html"
        />
      </OpsRow>
      <OpsRow title={t('pages.ops.certStaging')}>
        <Switch
          aria-label={t('pages.ops.certStaging')}
          checked={certStaging}
          onChange={setCertStaging}
        />
      </OpsRow>
      <OpsRow title={t('pages.ops.certStandalone')} description={t('pages.ops.certStandaloneHint')}>
        <Switch
          aria-label={t('pages.ops.certStandalone')}
          checked={certStandalone}
          onChange={setCertStandalone}
        />
      </OpsRow>
      <OpsRow
        title="自动续签"
        description="每日检查证书，30 天内到期时自动续签，并重启 Nginx、Sing-box、Xray。"
      >
        <Space>
          <Switch
            aria-label="自动续签"
            checked={certRenewEnabled}
            onChange={(checked) => {
              setCertRenewEnabled(checked);
              void saveCertSchedule(checked, certRenewTime);
            }}
          />
          <Input
            aria-label="自动续签"
            style={{ width: 110 }}
            value={certRenewTime}
            placeholder="04:00"
            onChange={(event) => setCertRenewTime(event.target.value)}
            onBlur={() => void saveCertSchedule(certRenewEnabled, certRenewTime)}
          />
        </Space>
      </OpsRow>
      {certRenewError ? (
        <Alert
          style={{ marginTop: 12 }}
          type="error"
          showIcon
          message={`自动续签失败（${certRenewAt}）：${certRenewError}`}
        />
      ) : certRenewOK ? (
        <Alert
          style={{ marginTop: 12 }}
          type="success"
          showIcon
          message={`自动续签成功（${certRenewAt}）`}
        />
      ) : null}
      <OpsRow title="保存配置" description="保存域名、邮箱、验证方式和 Token，不会申请证书。">
        <Button onClick={() => void saveCertConfig()}>保存</Button>
      </OpsRow>
      <OpsRow title={t('pages.ops.certIssue')}>
        <Button
          type="primary"
          loading={certIssuing}
          disabled={certIssuing}
          onClick={() => void issueCertificate()}
        >
          {certIssuing ? t('pages.ops.certIssuing') : t('pages.ops.certIssue')}
        </Button>
      </OpsRow>
      {certNotice ? (
        <Alert
          style={{ marginTop: 12 }}
          type={certNotice.level}
          showIcon
          message={certNotice.text}
        />
      ) : null}
      {certOutput ? (
        <Input.TextArea
          aria-label={t('pages.ops.certStatus')}
          style={{ marginTop: 12, fontFamily: 'monospace' }}
          rows={8}
          value={certOutput}
          readOnly
        />
      ) : null}
    </>
  );

  const expiring = certs.filter((cert) => cert.days < 30).length;
  const certsBody = (
    <>
      <OpsRow
        title={t('pages.ops.certStatus')}
        description={
          certs.length === 0
            ? t('pages.ops.noCerts')
            : t('pages.ops.certsFound', { count: certs.length, expiring })
        }
      >
        <Tag color={certs.length === 0 ? 'red' : expiring > 0 ? 'orange' : 'green'}>
          {certs.length === 0 ? t('pages.ops.noCerts') : t('pages.ops.certStatusOk')}
        </Tag>
      </OpsRow>
      {certs.map((cert) => (
        <OpsRow
          key={cert.path}
          title={cert.owner}
          description={cert.error || `${cert.subject} · ${cert.issuer}`}
        >
          {cert.error ? (
            <Tag color="red">{cert.error}</Tag>
          ) : (
            <Tag color={cert.days < 30 ? 'orange' : 'green'}>{cert.notAfter}</Tag>
          )}
        </OpsRow>
      ))}
    </>
  );

  const logRows = groupLogTones(logLines.split('\n').filter((line) => line.trim() !== ''));
  const filterTone: OpsLogTone | null =
    logLevel === 'all' ? null : logLevel === 'warning' ? 'warn' : (logLevel as OpsLogTone);
  const visibleRows = logRows.filter((row) => filterTone === null || row.tone === filterTone);
  const visibleLogs = visibleRows.map((row) => row.line);

  const logColor = (tone: OpsLogTone | null): string => {
    if (tone === 'error') return 'var(--ant-color-error, #ff7875)';
    if (tone === 'warn') return 'var(--ant-color-warning, #ffc53d)';
    if (tone === 'info') return 'var(--ant-color-info, #69b1ff)';
    if (tone === 'debug') return 'var(--ant-color-text-tertiary, #8c8c8c)';
    return 'var(--ant-color-text)';
  };

  const downloadLogs = () => {
    const blob = new Blob([visibleLogs.join('\n')], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `xs-ui-${service}.log`;
    link.click();
    URL.revokeObjectURL(url);
  };

  const logsBody = (
    <>
      <OpsRow title={t('pages.ops.tabLogs')}>
        <Space wrap>
          <Select
            aria-label={t('pages.ops.tabLogs')}
            value={service}
            style={{ width: 140 }}
            onChange={setService}
            options={['panel', 'xray', 'sing-box', 'nginx'].map((value) => ({
              value,
              label: coreDisplayName(value),
            }))}
          />
          <Select
            aria-label={t('pages.ops.tabLogs')}
            value={logLevel}
            style={{ width: 120 }}
            onChange={setLogLevel}
            options={[
              { value: 'all', label: t('pages.ops.logLevelAll') },
              { value: 'debug', label: 'DEBUG' },
              { value: 'info', label: 'INFO' },
              { value: 'warning', label: 'WARNING' },
              { value: 'error', label: 'ERROR' },
            ]}
          />
          <Select
            aria-label={t('pages.ops.tabLogs')}
            value={logCount}
            style={{ width: 110 }}
            onChange={setLogCount}
            options={[20, 50, 100, 200, 500].map((value) => ({ value, label: `${value}` }))}
          />
          <Checkbox checked={autoUpdate} onChange={(event) => setAutoUpdate(event.target.checked)}>
            {t('pages.ops.autoUpdate')}
          </Checkbox>
          <Button
            icon={<SyncOutlined aria-hidden />}
            loading={pending === 'logs-refresh'}
            disabled={busy && pending !== 'logs-refresh'}
            onClick={() => void run('logs-refresh', loadLogs)}
          >
            {t('pages.ops.refresh')}
          </Button>
          <Button icon={<DownloadOutlined aria-hidden />} onClick={downloadLogs}>
            {t('pages.ops.downloadLogs')}
          </Button>
        </Space>
      </OpsRow>
      <div
        id="ops-logs"
        style={{
          marginTop: 12,
          height: 'calc(100vh - 280px)',
          minHeight: 360,
          overflow: 'auto',
          background: 'var(--ant-color-bg-container)',
          border: '1px solid var(--ant-color-border)',
          borderRadius: 8,
          padding: '8px 12px',
          fontFamily: 'monospace',
          fontSize: 14,
          lineHeight: 1.6,
        }}
      >
        {visibleLogs.length === 0 ? (
          <Typography.Text type="secondary">{t('pages.ops.noLogs')}</Typography.Text>
        ) : (
          visibleRows.map((row, index) => (
            <div
              key={`${index}-${row.line.slice(0, 24)}`}
              style={{ color: logColor(row.tone), whiteSpace: 'pre-wrap' }}
            >
              {row.line}
            </div>
          ))
        )}
      </div>
    </>
  );

  const doctorBody = (
    <>
      <OpsRow title={t('pages.ops.tabDoctor')}>
        <Button
          icon={<ToolOutlined aria-hidden />}
          {...actionState('doctor')}
          onClick={() => void run('doctor', load)}
        >
          {t('pages.ops.runCheck')}
        </Button>
      </OpsRow>
      {checks.map((check) => (
        <OpsRow
          key={`${check.level}-${check.title}`}
          title={check.title}
          description={check.detail}
        >
          <Alert
            type={levelType(check.level)}
            showIcon
            message={check.level === 'ok' ? 'OK' : check.level.toUpperCase()}
          />
        </OpsRow>
      ))}
    </>
  );

  const saveRetention = async () => {
    await run('retention-save', async () => {
      const msg = await HttpUtil.post('/panel/api/ops/retention', retention);
      if (msg.success) {
        messageApi.success(t('pages.ops.saved'));
      }
    });
  };

  const snapshotsBody = (
    <>
      <OpsRow
        title={
          <Space>
            {t('pages.ops.snapshotRetentionCount')}
            <Tooltip title={t('pages.ops.snapshotRetentionCountHint')}>
              <QuestionCircleOutlined aria-hidden />
            </Tooltip>
          </Space>
        }
      >
        <Space>
          <InputNumber
            aria-label={t('pages.ops.snapshotRetentionCount')}
            min={0}
            max={1000}
            value={retention.snapshotKeep}
            onChange={(value) =>
              setRetention((current) => ({ ...current, snapshotKeep: Number(value ?? 0) }))
            }
          />
          <Button {...actionState('retention-save')} onClick={() => void saveRetention()}>
            {t('pages.ops.save')}
          </Button>
        </Space>
      </OpsRow>
      <OpsRow title={t('pages.ops.tabSnapshots')}>
        <Button
          type="primary"
          icon={<CameraOutlined aria-hidden />}
          {...actionState('snapshot-create')}
          onClick={() => void createSnapshot()}
        >
          {t('pages.ops.createSnapshot')}
        </Button>
      </OpsRow>
      {snapshots.map((snapshot) => (
        <OpsRow
          key={snapshot.name}
          title={snapshot.name}
          description={`${new Date(snapshot.createdAt).toLocaleString()} 路 ${snapshot.size} B`}
        >
          <Space>
            <Button
              {...actionState(`snapshot-restore-${snapshot.name}`)}
              onClick={() => void restoreSnapshot(snapshot.name)}
            >
              {t('pages.ops.restore')}
            </Button>
            <Button
              disabled={busy}
              onClick={() =>
                window.open(withBasePath(`/panel/api/ops/snapshots/${snapshot.name}/download`))
              }
            >
              {t('pages.ops.download')}
            </Button>
            <Button
              danger
              {...actionState(`snapshot-delete-${snapshot.name}`)}
              onClick={() => void deleteSnapshot(snapshot.name)}
            >
              {t('pages.ops.delete')}
            </Button>
          </Space>
        </OpsRow>
      ))}
    </>
  );

  const auditBody = (
    <>
      <OpsRow
        title={
          <Space>
            {t('pages.ops.auditRetentionDays')}
            <Tooltip title={t('pages.ops.auditRetentionDaysHint')}>
              <QuestionCircleOutlined aria-hidden />
            </Tooltip>
          </Space>
        }
      >
        <Space>
          <InputNumber
            aria-label={t('pages.ops.auditRetentionDays')}
            min={0}
            max={3650}
            value={retention.auditDays}
            onChange={(value) =>
              setRetention((current) => ({ ...current, auditDays: Number(value ?? 0) }))
            }
          />
          <Button {...actionState('retention-save')} onClick={() => void saveRetention()}>
            {t('pages.ops.save')}
          </Button>
        </Space>
      </OpsRow>
      {audit.map((entry) => (
        <OpsRow
          key={entry.id}
          title={`${new Date(entry.at).toLocaleString()} 路 ${entry.action}`}
          description={`${entry.actor} 路 ${entry.detail}`}
        />
      ))}
    </>
  );

  const alerts = checks.filter((check) => check.level !== 'ok');

  const alertsBody = (
    <>
      <OpsRow title={t('pages.ops.webhookHint')}>
        <Space.Compact>
          <Input
            aria-label={t('pages.ops.webhookHint')}
            style={{ width: 320 }}
            value={webhook}
            onChange={(event) => setWebhook(event.target.value)}
            placeholder="https://example.com/webhook"
          />
          <Button {...actionState('webhook-save')} onClick={() => void saveWebhook()}>
            {t('pages.ops.save')}
          </Button>
        </Space.Compact>
      </OpsRow>
      <OpsRow title="Monitor URL" description="Probe every 2 minutes; alert on failure or 5xx.">
        <Input
          aria-label="Monitor URL"
          style={{ width: 320 }}
          value={monitor}
          onChange={(event) => setMonitor(event.target.value)}
          placeholder="https://manager.example.com/managerxsui/"
        />
      </OpsRow>
      <OpsRow title={t('pages.ops.testWebhook')}>
        <Button {...actionState('webhook-test')} onClick={() => void testWebhook()}>
          {t('pages.ops.testWebhook')}
        </Button>
      </OpsRow>
      {alerts.length === 0 ? (
        <Typography.Text type="secondary">{t('pages.ops.emptyAlerts')}</Typography.Text>
      ) : (
        alerts.map((alert) => (
          <OpsRow
            key={`${alert.title}-${alert.detail}`}
            title={alert.title}
            description={alert.detail}
          >
            <Tag color={alert.level === 'error' ? 'red' : 'orange'}>
              {alert.level.toUpperCase()}
            </Tag>
          </OpsRow>
        ))
      )}
    </>
  );

  const topologyBody =
    topology.length === 0 ? (
      <Typography.Text type="secondary">{t('pages.ops.emptyTopology')}</Typography.Text>
    ) : (
      topology.map((entry) => (
        <OpsRow
          key={entry.domain}
          title={entry.domain}
          description={`${entry.kind} 路 ${entry.backend}`}
        >
          <Tag color={entry.enabled ? 'green' : 'default'}>{entry.enabled ? 'on' : 'off'}</Tag>
        </OpsRow>
      ))
    );

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout style={{ minHeight: '100vh' }}>
        <AppSidebar />
        <Layout.Content style={{ padding: 16 }}>
          <Card>
            <Spin
              aria-live="off"
              spinning={!fetched || busy}
              delay={200}
              description={t('loading')}
              size="large"
            >
              {!fetched ? (
                <div className="loading-spacer" />
              ) : loadFailed ? (
                <Result
                  status="error"
                  title={t('somethingWentWrong')}
                  extra={
                    <Button
                      type="primary"
                      {...actionState('reload')}
                      onClick={() => void run('reload', load)}
                    >
                      {t('refresh')}
                    </Button>
                  }
                />
              ) : (
                <Tabs
                  activeKey={activeTab}
                  onChange={setActiveTab}
                  items={[
                    {
                      key: 'cores',
                      label: t('pages.ops.tabCores'),
                      icon: <DashboardOutlined aria-hidden />,
                      children: coresBody,
                    },
                    {
                      key: 'ports',
                      label: t('pages.ops.tabPorts'),
                      icon: <CloudServerOutlined aria-hidden />,
                      children: portsBody,
                    },
                    {
                      key: 'certs',
                      label: t('pages.ops.tabCerts'),
                      icon: <SafetyCertificateOutlined aria-hidden />,
                      children: (
                        <>
                          {certFormBody}
                          {certsBody}
                        </>
                      ),
                    },
                    {
                      key: 'logs',
                      label: t('pages.ops.tabLogs'),
                      icon: <FileTextOutlined aria-hidden />,
                      children: logsBody,
                    },
                    {
                      key: 'doctor',
                      label: t('pages.ops.tabDoctor'),
                      icon: <ToolOutlined aria-hidden />,
                      children: doctorBody,
                    },
                    {
                      key: 'snapshots',
                      label: t('pages.ops.tabSnapshots'),
                      icon: <CameraOutlined aria-hidden />,
                      children: snapshotsBody,
                    },
                    {
                      key: 'audit',
                      label: t('pages.ops.tabAudit'),
                      icon: <AuditOutlined aria-hidden />,
                      children: auditBody,
                    },
                    {
                      key: 'alerts',
                      label: t('pages.ops.tabAlerts'),
                      icon: <BellOutlined aria-hidden />,
                      children: alertsBody,
                    },
                    {
                      key: 'topology',
                      label: t('pages.ops.tabTopology'),
                      icon: <ApartmentOutlined aria-hidden />,
                      children: topologyBody,
                    },
                  ]}
                />
              )}
            </Spin>
          </Card>
        </Layout.Content>
      </Layout>
    </ConfigProvider>
  );
}
