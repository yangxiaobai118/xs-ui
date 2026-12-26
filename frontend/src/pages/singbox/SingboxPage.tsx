import { useCallback, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Col,
  Collapse,
  ConfigProvider,
  Input,
  InputNumber,
  message,
  Layout,
  Modal,
  Result,
  Row,
  Select,
  Space,
  Spin,
  Switch,
  Table,
  Tabs,
  Tag,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined,
  SyncOutlined,
} from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { selectTagRender } from '@/components/form';
import { useTheme } from '@/hooks/useTheme';
import { HttpUtil, SizeFormatter } from '@/utils';
import { coreVersion } from '@/lib/coreVersion';
import { usePendingAction } from '@/hooks/usePendingAction';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import {
  readSingboxInboundSort,
  writeSingboxInboundSort,
  type SingboxInboundSortState,
} from './inboundSortState';
import './SingboxPage.css';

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
  frontPort: number;
  security: string;
  network: string;
  path: string;
  hostHeader: string;
  grpcServiceName: string;
  wsMaxEarlyData: number;
  wsEarlyDataHeader: string;
  multiplex: boolean;
  multiplexProtocol: string;
  multiplexMaxStreams: number;
  sniff: boolean;
  sniffOverrideDestination: boolean;
  domainStrategy: string;
  detour: string;
  masquerade: string;
  idleCheckInterval: string;
  idleTimeout: string;
  minIdleSession: number;
  paddingMode: string;
  paddingScheme: string;
  heartbeat: string;
  sni: string;
  alpn: string;
  certFile: string;
  keyFile: string;
  realityDest: string;
  realityPrivateKey: string;
  realityShortIds: string;
  tlsId?: number;
  method: string;
  password: string;
  upMbps: number;
  downMbps: number;
  obfsType: string;
  obfsPassword: string;
  congestionControl: string;
  zeroRtt: boolean;
  handshakeServer: string;
  handshakePort: number;
  version: string;
  settings: string;
  enable: boolean;
  clientCount: number;
  up: number;
  down: number;
}

interface SingboxBulkResult {
  affected: number;
  missing?: number[];
}

interface SingboxStatus {
  installed: boolean;
  configured?: boolean;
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

interface SingboxTLS {
  id: number;
  name: string;
  server: string;
  client: string;
}

interface TLSForm {
  id?: number;
  name: string;
  mode: 'tls' | 'reality';
  sni: string;
  alpn: string[];
  certFile: string;
  keyFile: string;
  handshakeServer: string;
  handshakePort: number;
  privateKey: string;
  publicKey: string;
  shortIds: string;
  fingerprint: string;
  minVersion: string;
  maxVersion: string;
  cipherSuites: string[];
  certMode: 'path' | 'content';
  certContent: string;
  keyContent: string;
  disableSni: boolean;
  allowInsecure: boolean;
  echEnabled: boolean;
  echKey: string;
  echConfig: string;
}

const emptyTLSForm = (): TLSForm => ({
  name: '',
  mode: 'tls',
  sni: '',
  alpn: ['h2', 'http/1.1'],
  certFile: '',
  keyFile: '',
  certMode: 'path',
  minVersion: '1.2',
  maxVersion: '1.3',
  cipherSuites: [],
  certContent: '',
  keyContent: '',
  disableSni: false,
  allowInsecure: false,
  echEnabled: false,
  echKey: '',
  echConfig: '',
  handshakeServer: 'www.microsoft.com',
  handshakePort: 443,
  privateKey: '',
  publicKey: '',
  shortIds: '',
  fingerprint: 'chrome',
});

interface InboundDraft {
  id?: number;
  tlsId?: number;
  protocol: string;
  tag: string;
  port: number;
  listen: string;
  frontDomain: string;
  frontPort: number;
  security: string;
  network: string;
  path: string;
  hostHeader: string;
  grpcServiceName: string;
  wsMaxEarlyData: number;
  wsEarlyDataHeader: string;
  multiplex: boolean;
  multiplexProtocol: string;
  multiplexMaxStreams: number;
  sniff: boolean;
  sniffOverrideDestination: boolean;
  domainStrategy: string;
  detour: string;
  masquerade: string;
  idleCheckInterval: string;
  idleTimeout: string;
  minIdleSession: number;
  paddingMode: string;
  paddingScheme: string;
  heartbeat: string;
  sni: string;
  alpn: string;
  certFile: string;
  keyFile: string;
  realityDest: string;
  realityPrivateKey: string;
  realityShortIds: string;
  method: string;
  password: string;
  upMbps: number;
  downMbps: number;
  obfsType: string;
  obfsPassword: string;
  congestionControl: string;
  zeroRtt: boolean;
  handshakeServer: string;
  handshakePort: number;
  version: string;
  settings: string;
}

function emptyDraft(): InboundDraft {
  return {
    protocol: 'anytls',
    tag: '',
    port: 20443,
    listen: '127.0.0.1',
    frontDomain: '',
    frontPort: 0,
    security: 'tls',
    network: 'tcp',
    path: '',
    hostHeader: '',
    grpcServiceName: '',
    wsMaxEarlyData: 0,
    wsEarlyDataHeader: '',
    multiplex: false,
    multiplexProtocol: 'smux',
    multiplexMaxStreams: 0,
    sniff: false,
    sniffOverrideDestination: false,
    domainStrategy: '',
    detour: '',
    masquerade: '',
    idleCheckInterval: '',
    idleTimeout: '',
    minIdleSession: 0,
    paddingMode: '',
    paddingScheme: '',
    heartbeat: '',
    sni: '',
    alpn: '',
    certFile: '',
    keyFile: '',
    realityDest: '',
    realityPrivateKey: '',
    realityShortIds: '',
    method: '',
    password: '',
    upMbps: 0,
    downMbps: 0,
    obfsType: '',
    obfsPassword: '',
    congestionControl: '',
    zeroRtt: false,
    handshakeServer: '',
    handshakePort: 443,
    version: '',
    settings: '',
  };
}

const randomHex = (length: number) =>
  Array.from({ length }, () => Math.floor(Math.random() * 16).toString(16)).join('');

// Protocols whose config always renders a TLS block, so their fields stay
// visible even when no explicit security choice exists.
const TLS_REQUIRED_PROTOCOLS = new Set(['hysteria2', 'tuic', 'anytls', 'naive', 'hysteria']);

const ALPN_OPTIONS = ['h3', 'h2', 'http/1.1'];

const SHADOWSOCKS_METHODS = [
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
  'aes-128-gcm',
  'aes-192-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  'xchacha20-ietf-poly1305',
  'none',
];

const CONGESTION_CONTROLS = ['cubic', 'new_reno', 'bbr'];

const SOCKS_AUTH_HINT =
  '入站数据模型没有用户名字段：socks / http 的用户名与密码在「客户端」中配置（用户名 = 客户端名称，密码 = 客户端密码），此处的入站密码不会生效。';

interface InboundFormLayout {
  generic: boolean;
  transport: boolean;
  security: boolean;
  tls: boolean;
  reality: boolean;
  method: boolean;
  password: boolean;
  rate: boolean;
  obfs: boolean;
  congestion: boolean;
  zeroRtt: boolean;
  handshake: boolean;
  version: boolean;
  socksAuth: boolean;
}

function baseLayout(patch: Partial<InboundFormLayout>): InboundFormLayout {
  return {
    generic: false,
    transport: false,
    security: false,
    tls: false,
    reality: false,
    method: false,
    password: false,
    rate: false,
    obfs: false,
    congestion: false,
    zeroRtt: false,
    handshake: false,
    version: false,
    socksAuth: false,
    ...patch,
  };
}

function inboundFormLayout(protocol: string, needs: string[] = []): InboundFormLayout {
  const requires = (need: string) => needs.includes(need);
  switch (protocol) {
    case 'vless':
    case 'vmess':
      return baseLayout({ transport: true, security: true, tls: true, reality: true });
    case 'trojan':
      return baseLayout({ transport: true, security: true, tls: true, password: true });
    case 'shadowsocks':
      return baseLayout({ method: true, password: true });
    case 'hysteria2':
      return baseLayout({ password: true, rate: true, obfs: true, tls: true });
    case 'tuic':
      return baseLayout({ password: true, rate: true, congestion: true, zeroRtt: true, tls: true });
    case 'shadowtls':
      return baseLayout({ version: true, password: true, handshake: true, security: true });
    case 'anytls':
      return baseLayout({ password: true, tls: true });
    case 'socks':
    case 'http':
      return baseLayout({ password: true, socksAuth: true });
    default:
      return baseLayout({
        generic: true,
        tls: TLS_REQUIRED_PROTOCOLS.has(protocol),
        method: requires('method'),
        password: requires('password') || requires('psk'),
        version: requires('version'),
        rate: requires('upMbps') || requires('downMbps'),
      });
  }
}

function fallbackTransports(protocol: string): string[] {
  switch (protocol) {
    case 'vless':
    case 'vmess':
    case 'trojan':
      return ['tcp', 'ws', 'grpc', 'h2', 'httpupgrade'];
    case 'hysteria2':
    case 'tuic':
    case 'hysteria':
      return ['quic'];
    default:
      return ['tcp'];
  }
}

function fallbackSecurities(protocol: string): string[] {
  switch (protocol) {
    case 'vless':
      return ['none', 'tls', 'reality'];
    case 'vmess':
      return ['none', 'tls'];
    case 'trojan':
    case 'hysteria2':
    case 'tuic':
    case 'anytls':
    case 'naive':
    case 'hysteria':
      return ['tls'];
    default:
      return ['none'];
  }
}

interface FieldProps {
  label?: ReactNode;
  hint?: ReactNode;
  span?: number;
  children: ReactNode;
}

function Field({ label, hint, span = 8, children }: FieldProps) {
  return (
    <Col span={span}>
      {label ? <Typography.Text>{label}</Typography.Text> : null}
      {children}
      {hint ? (
        <div style={{ marginTop: 4 }}>
          <Typography.Text type="secondary">{hint}</Typography.Text>
        </div>
      ) : null}
    </Col>
  );
}

interface InboundFormProps {
  draft: InboundDraft;
  onChange: (next: InboundDraft) => void;
  protocols: ProtocolSpec[];
  templates: SingboxTLS[];
  status: SingboxStatus | null;
  realityPublic: string;
  onGenerateRealityKeys: () => void;
}

function InboundForm({
  draft,
  onChange,
  protocols,
  templates,
  status,
  realityPublic,
  onGenerateRealityKeys,
}: InboundFormProps) {
  const { t } = useTranslation();
  const update = (patch: Partial<InboundDraft>) => onChange({ ...draft, ...patch });
  const spec = protocols.find((entry) => entry.name === draft.protocol);
  const layout = inboundFormLayout(draft.protocol, spec?.needs ?? []);
  const versionOptions = draft.protocol === 'shadowtls' ? ['1', '2', '3'] : ['4', '5'];
  const transports = spec?.transports.length ? spec.transports : fallbackTransports(draft.protocol);
  const securities = spec?.securities.length ? spec.securities : fallbackSecurities(draft.protocol);
  const supportsTlsTemplate = securities.some((value) => value === 'tls' || value === 'reality');
  const tlsRequired = TLS_REQUIRED_PROTOCOLS.has(draft.protocol);
  const noTemplate = !draft.tlsId;
  const sniVisible =
    layout.tls &&
    noTemplate &&
    (draft.security === 'tls' || draft.security === 'reality' || tlsRequired);
  const certVisible =
    layout.tls &&
    noTemplate &&
    draft.security !== 'reality' &&
    (draft.security === 'tls' || tlsRequired);
  const realityVisible = layout.reality && noTemplate && draft.security === 'reality';
  const pathHostVisible = layout.transport && draft.network !== 'tcp';

  const changeProtocol = (value: string) => {
    const nextSpec = protocols.find((entry) => entry.name === value);
    const nextTransports = nextSpec?.transports.length
      ? nextSpec.transports
      : fallbackTransports(value);
    const nextSecurities = nextSpec?.securities.length
      ? nextSpec.securities
      : fallbackSecurities(value);
    const nextLayout = inboundFormLayout(value, nextSpec?.needs ?? []);
    update({
      protocol: value,
      network: nextTransports[0] ?? 'tcp',
      security: nextSecurities[0] ?? 'none',
      tlsId: nextSecurities.some((item) => item === 'tls' || item === 'reality')
        ? draft.tlsId
        : undefined,
      method:
        value === 'shadowsocks' && !draft.method ? (SHADOWSOCKS_METHODS[0] ?? '') : draft.method,
      version:
        nextLayout.version && !draft.version ? (value === 'shadowtls' ? '3' : '5') : draft.version,
    });
  };

  return (
    <Space direction="vertical" style={{ width: '100%' }}>
      <Row gutter={12}>
        <Field span={8} label={t('protocol')}>
          <Select
            aria-label={t('protocol')}
            style={{ width: '100%' }}
            value={draft.protocol}
            options={protocols.map((entry) => ({ value: entry.name, label: entry.name }))}
            onChange={changeProtocol}
          />
        </Field>
        <Field span={8} label={t('pages.singbox.tag')}>
          <Space.Compact style={{ width: '100%' }}>
            <Input
              aria-label={t('pages.singbox.tag')}
              value={draft.tag}
              onChange={(event) => update({ tag: event.target.value })}
            />
            <Button
              icon={<SyncOutlined aria-hidden />}
              title={t('pages.singbox.random')}
              onClick={() => update({ tag: `sb-${randomHex(6)}` })}
            />
          </Space.Compact>
        </Field>
        <Field span={4} label={t('pages.singbox.port')}>
          <Space.Compact style={{ width: '100%' }}>
            <InputNumber
              aria-label={t('pages.singbox.port')}
              style={{ width: '100%' }}
              value={draft.port}
              onChange={(value) => update({ port: Number(value ?? 0) })}
            />
            <Button
              icon={<SyncOutlined aria-hidden />}
              title={t('pages.singbox.random')}
              onClick={() => update({ port: 20000 + Math.floor(Math.random() * 40000) })}
            />
          </Space.Compact>
        </Field>
        <Field span={4} label={t('pages.singbox.listen')}>
          <Input
            aria-label={t('pages.singbox.listen')}
            value={draft.listen}
            onChange={(event) => update({ listen: event.target.value })}
          />
        </Field>
      </Row>

      <Row gutter={12}>
        <Field span={8} label={t('pages.singbox.frontDomain')}>
          <Input
            aria-label={t('pages.singbox.frontDomain')}
            value={draft.frontDomain}
            onChange={(event) => update({ frontDomain: event.target.value })}
          />
        </Field>
        <Field span={8} label="前置端口">
          <InputNumber
            aria-label="前置端口"
            style={{ width: '100%' }}
            min={0}
            max={65535}
            value={draft.frontPort}
            onChange={(value) => update({ frontPort: Number(value ?? 0) })}
          />
        </Field>
        {layout.transport && (
          <Field span={8} label={t('pages.singbox.network')}>
            <Select
              aria-label={t('pages.singbox.network')}
              style={{ width: '100%' }}
              value={draft.network}
              options={transports.map((value) => ({ value, label: value }))}
              onChange={(value) => update({ network: value })}
            />
          </Field>
        )}
        {layout.security && (
          <Field span={8} label={t('pages.singbox.security')}>
            <Select
              aria-label={t('pages.singbox.security')}
              style={{ width: '100%' }}
              value={draft.security}
              options={securities.map((value) => ({ value, label: value }))}
              onChange={(value) => update({ security: value })}
            />
          </Field>
        )}
        {supportsTlsTemplate && (
          <Field
            span={8}
            label={t('pages.singbox.tls')}
            hint={draft.tlsId ? t('pages.singbox.tlsTemplateHint') : undefined}
          >
            <Select
              aria-label={t('pages.singbox.tls')}
              allowClear
              style={{ width: '100%' }}
              value={draft.tlsId}
              options={templates.map((item) => ({ value: item.id, label: item.name }))}
              onChange={(value) =>
                update({ tlsId: value ?? undefined, security: value ? 'tls' : draft.security })
              }
            />
          </Field>
        )}
      </Row>

      {layout.generic && (
        <Alert
          type="info"
          showIcon
          message="该协议暂无专用表单"
          description="当前只展示通用字段；协议特有参数（如 snell 版本、cloudflared token、tun 地址等）请通过下方「额外设置（JSON）」补充。"
        />
      )}

      {layout.method && (
        <Row gutter={12}>
          <Field span={8} label="加密方法">
            <Select
              aria-label="加密方法"
              showSearch
              allowClear
              style={{ width: '100%' }}
              placeholder="2022-blake3-aes-128-gcm"
              value={draft.method || undefined}
              options={SHADOWSOCKS_METHODS.map((value) => ({ value, label: value }))}
              onChange={(value) => update({ method: value ?? '' })}
            />
          </Field>
          {layout.password && (
            <Field span={8} label={t('pages.singbox.password')}>
              <Input
                aria-label={t('pages.singbox.password')}
                value={draft.password}
                onChange={(event) => update({ password: event.target.value })}
              />
            </Field>
          )}
        </Row>
      )}

      {layout.password && !layout.method && !layout.version && (
        <Row gutter={12}>
          <Field
            span={8}
            label={t('pages.singbox.password')}
            hint={layout.socksAuth ? SOCKS_AUTH_HINT : undefined}
          >
            <Input
              aria-label={t('pages.singbox.password')}
              value={draft.password}
              onChange={(event) => update({ password: event.target.value })}
            />
          </Field>
        </Row>
      )}

      {layout.rate && (
        <Row gutter={12}>
          <Field span={8} label="上行速率（Mbps）">
            <InputNumber
              aria-label="上行速率（Mbps）"
              min={0}
              style={{ width: '100%' }}
              value={draft.upMbps}
              onChange={(value) => update({ upMbps: Number(value ?? 0) })}
            />
          </Field>
          <Field span={8} label="下行速率（Mbps）">
            <InputNumber
              aria-label="下行速率（Mbps）"
              min={0}
              style={{ width: '100%' }}
              value={draft.downMbps}
              onChange={(value) => update({ downMbps: Number(value ?? 0) })}
            />
          </Field>
        </Row>
      )}

      {layout.obfs && (
        <Row gutter={12}>
          <Field span={8} label="混淆类型">
            <Select
              aria-label="混淆类型"
              allowClear
              style={{ width: '100%' }}
              placeholder="salamander"
              value={draft.obfsType || undefined}
              options={[{ value: 'salamander', label: 'salamander' }]}
              onChange={(value) => update({ obfsType: value ?? '' })}
            />
          </Field>
          <Field span={8} label="混淆密码" hint="填写混淆密码后才会在配置中生成 obfs 段。">
            <Input
              aria-label="混淆密码"
              value={draft.obfsPassword}
              onChange={(event) => update({ obfsPassword: event.target.value })}
            />
          </Field>
        </Row>
      )}

      {(layout.congestion || layout.zeroRtt) && (
        <Row gutter={12}>
          {layout.congestion && (
            <Field span={8} label="拥塞控制">
              <Select
                aria-label="拥塞控制"
                allowClear
                style={{ width: '100%' }}
                placeholder="cubic"
                value={draft.congestionControl || undefined}
                options={CONGESTION_CONTROLS.map((value) => ({ value, label: value }))}
                onChange={(value) => update({ congestionControl: value ?? '' })}
              />
            </Field>
          )}
          {layout.zeroRtt && (
            <Field span={8} label="0-RTT 握手">
              <Switch
                aria-label="0-RTT 握手"
                checked={draft.zeroRtt}
                onChange={(checked) => update({ zeroRtt: checked })}
              />
            </Field>
          )}
        </Row>
      )}

      {layout.version && (
        <Row gutter={12}>
          <Field span={4} label="版本">
            <Select
              aria-label="版本"
              style={{ width: '100%' }}
              placeholder="3"
              value={draft.version || undefined}
              options={versionOptions.map((value) => ({ value, label: value }))}
              onChange={(value) => update({ version: value })}
            />
          </Field>
          {layout.password && (
            <Field span={8} label={t('pages.singbox.password')}>
              <Input
                aria-label={t('pages.singbox.password')}
                value={draft.password}
                onChange={(event) => update({ password: event.target.value })}
              />
            </Field>
          )}
        </Row>
      )}

      {layout.handshake && (
        <Row gutter={12}>
          <Field span={8} label="握手服务器">
            <Input
              aria-label="握手服务器"
              placeholder="www.bing.com"
              value={draft.handshakeServer}
              onChange={(event) => update({ handshakeServer: event.target.value })}
            />
          </Field>
          <Field span={4} label="握手端口">
            <InputNumber
              aria-label="握手端口"
              min={1}
              max={65535}
              style={{ width: '100%' }}
              value={draft.handshakePort}
              onChange={(value) => update({ handshakePort: Number(value ?? 443) })}
            />
          </Field>
        </Row>
      )}

      {sniVisible && (
        <Row gutter={12}>
          <Field span={8} label={t('pages.singbox.sni')}>
            <Space.Compact style={{ width: '100%' }}>
              <Input
                aria-label={t('pages.singbox.sni')}
                value={draft.sni}
                onChange={(event) => update({ sni: event.target.value })}
              />
              <Button
                icon={<SyncOutlined aria-hidden />}
                title={t('pages.singbox.random')}
                onClick={() => update({ sni: `${randomHex(8)}.com` })}
              />
            </Space.Compact>
          </Field>
          <Field span={8} label={t('pages.singbox.alpn')}>
            <Select
              aria-label={t('pages.singbox.alpn')}
              mode="multiple"
              tagRender={selectTagRender}
              style={{ width: '100%' }}
              placeholder="h3, h2, http/1.1"
              value={
                draft.alpn
                  ? draft.alpn
                      .split(',')
                      .map((item) => item.trim())
                      .filter(Boolean)
                  : []
              }
              options={ALPN_OPTIONS.map((value) => ({ value, label: value }))}
              onChange={(values) => update({ alpn: values.join(',') })}
            />
          </Field>
        </Row>
      )}

      {certVisible && (
        <Row gutter={12}>
          <Field span={8} label={t('pages.singbox.certFile')}>
            <Input
              aria-label={t('pages.singbox.certFile')}
              placeholder={status?.panelCertFile ?? ''}
              value={draft.certFile}
              onChange={(event) => update({ certFile: event.target.value })}
            />
          </Field>
          <Field span={8} label={t('pages.singbox.keyFile')}>
            <Input
              aria-label={t('pages.singbox.keyFile')}
              placeholder={status?.panelKeyFile ?? ''}
              value={draft.keyFile}
              onChange={(event) => update({ keyFile: event.target.value })}
            />
          </Field>
          <Field span={8} hint={t('pages.singbox.tlsHint')}>
            <Button
              size="small"
              onClick={() =>
                update({
                  certFile: status?.panelCertFile ?? '',
                  keyFile: status?.panelKeyFile ?? '',
                })
              }
            >
              {t('pages.singbox.usePanelCert')}
            </Button>
          </Field>
        </Row>
      )}

      {realityVisible && (
        <>
          <Row gutter={12}>
            <Field span={8} label={t('pages.singbox.realityDest')}>
              <Input
                aria-label={t('pages.singbox.realityDest')}
                placeholder="www.bing.com:443"
                value={draft.realityDest}
                onChange={(event) => update({ realityDest: event.target.value })}
              />
            </Field>
            <Field span={8} label={t('pages.singbox.realityPrivateKey')}>
              <Space.Compact style={{ width: '100%' }}>
                <Input
                  aria-label={t('pages.singbox.realityPrivateKey')}
                  value={draft.realityPrivateKey}
                  onChange={(event) => update({ realityPrivateKey: event.target.value })}
                />
                <Button
                  icon={<SyncOutlined aria-hidden />}
                  title={t('pages.singbox.generateKeys')}
                  onClick={onGenerateRealityKeys}
                />
              </Space.Compact>
            </Field>
            <Field span={8} label={t('pages.singbox.realityShortIds')}>
              <Space.Compact style={{ width: '100%' }}>
                <Input
                  aria-label={t('pages.singbox.realityShortIds')}
                  value={draft.realityShortIds}
                  onChange={(event) => update({ realityShortIds: event.target.value })}
                />
                <Button
                  icon={<SyncOutlined aria-hidden />}
                  title={t('pages.singbox.random')}
                  onClick={() => update({ realityShortIds: randomHex(16) })}
                />
              </Space.Compact>
            </Field>
          </Row>
          <Row gutter={12}>
            <Field span={8} label={t('pages.singbox.realityPublicKey')}>
              <Input
                aria-label={t('pages.singbox.realityPublicKey')}
                readOnly
                value={realityPublic}
                placeholder={t('pages.singbox.generateKeys')}
              />
            </Field>
          </Row>
        </>
      )}

      {pathHostVisible && (
        <Row gutter={12}>
          <Field
            span={8}
            label={t('path')}
            hint={draft.network === 'grpc' ? 'gRPC 服务名，留空时使用 grpc。' : undefined}
          >
            <Input
              aria-label={t('path')}
              value={draft.path}
              onChange={(event) => update({ path: event.target.value })}
            />
          </Field>
          <Field span={8} label={t('host')}>
            <Input
              aria-label={t('host')}
              value={draft.hostHeader}
              onChange={(event) => update({ hostHeader: event.target.value })}
            />
          </Field>
        </Row>
      )}

      {draft.network === 'ws' && (
        <Row gutter={12}>
          <Field span={8} label="WS Max Early Data">
            <InputNumber
              aria-label="WS Max Early Data"
              style={{ width: '100%' }}
              min={0}
              value={draft.wsMaxEarlyData}
              onChange={(value) => update({ wsMaxEarlyData: Number(value ?? 0) })}
            />
          </Field>
          <Field span={8} label="WS Early Data Header">
            <Input
              aria-label="WS Early Data Header"
              value={draft.wsEarlyDataHeader}
              onChange={(event) => update({ wsEarlyDataHeader: event.target.value })}
            />
          </Field>
        </Row>
      )}
      {draft.network === 'grpc' && (
        <Row gutter={12}>
          <Field span={8} label="gRPC Service Name">
            <Input
              aria-label="gRPC Service Name"
              value={draft.grpcServiceName}
              onChange={(event) => update({ grpcServiceName: event.target.value })}
            />
          </Field>
        </Row>
      )}
      <Row gutter={12}>
        <Field span={8} label="Multiplex">
          <Switch
            aria-label="Multiplex"
            checked={draft.multiplex}
            onChange={(checked) => update({ multiplex: checked })}
          />
        </Field>
        {draft.multiplex && (
          <>
            <Field span={8} label="Multiplex Protocol">
              <Select
                aria-label="Multiplex Protocol"
                style={{ width: '100%' }}
                value={draft.multiplexProtocol}
                options={['smux', 'yamux', 'h2mux'].map((value) => ({ value, label: value }))}
                onChange={(value) => update({ multiplexProtocol: value })}
              />
            </Field>
            <Field span={8} label="Multiplex Max Streams">
              <InputNumber
                aria-label="Multiplex Max Streams"
                style={{ width: '100%' }}
                min={0}
                value={draft.multiplexMaxStreams}
                onChange={(value) => update({ multiplexMaxStreams: Number(value ?? 0) })}
              />
            </Field>
          </>
        )}
      </Row>

      <Row gutter={12}>
        <Field span={6} label={t('pages.singbox.sniff')}>
          <Switch
            aria-label={t('pages.singbox.sniff')}
            checked={draft.sniff}
            onChange={(checked) => update({ sniff: checked })}
          />
        </Field>
        <Field span={6} label={t('pages.singbox.sniffOverride')}>
          <Switch
            aria-label={t('pages.singbox.sniffOverride')}
            checked={draft.sniffOverrideDestination}
            onChange={(checked) => update({ sniffOverrideDestination: checked })}
          />
        </Field>
        <Field span={6} label={t('pages.singbox.domainStrategy')}>
          <Select
            aria-label={t('pages.singbox.domainStrategy')}
            style={{ width: '100%' }}
            allowClear
            value={draft.domainStrategy || undefined}
            options={['prefer_ipv4', 'prefer_ipv6', 'ipv4_only', 'ipv6_only'].map((value) => ({
              value,
              label: value,
            }))}
            onChange={(value) => update({ domainStrategy: value ?? '' })}
          />
        </Field>
        <Field span={6} label="Detour">
          <Input
            aria-label="Detour"
            value={draft.detour}
            onChange={(event) => update({ detour: event.target.value })}
          />
        </Field>
      </Row>
      {draft.protocol === 'hysteria2' && (
        <Row gutter={12}>
          <Field span={12} label={t('pages.singbox.masquerade')}>
            <Input
              aria-label={t('pages.singbox.masquerade')}
              value={draft.masquerade}
              placeholder="https://example.com"
              onChange={(event) => update({ masquerade: event.target.value })}
            />
          </Field>
        </Row>
      )}

      {draft.protocol === 'anytls' && (
        <Row gutter={12}>
          <Field span={8} label="AnyTLS idle check interval">
            <Input
              aria-label="AnyTLS idle check interval"
              value={draft.idleCheckInterval}
              placeholder="30s"
              onChange={(event) => update({ idleCheckInterval: event.target.value })}
            />
          </Field>
          <Field span={8} label="AnyTLS idle timeout">
            <Input
              aria-label="AnyTLS idle timeout"
              value={draft.idleTimeout}
              placeholder="30s"
              onChange={(event) => update({ idleTimeout: event.target.value })}
            />
          </Field>
          <Field span={8} label="AnyTLS min idle session">
            <InputNumber
              aria-label="AnyTLS min idle session"
              style={{ width: '100%' }}
              min={0}
              value={draft.minIdleSession}
              onChange={(value) => update({ minIdleSession: Number(value ?? 0) })}
            />
          </Field>
        </Row>
      )}
      {draft.protocol === 'anytls' && (
        <Row gutter={12}>
          <Field span={8} label="AnyTLS padding">
            <Select
              aria-label="AnyTLS padding"
              style={{ width: '100%' }}
              allowClear
              value={draft.paddingMode || undefined}
              options={[
                { value: 'default', label: 'Default' },
                { value: 'random', label: 'Random' },
                { value: 'custom', label: 'Custom' },
              ]}
              onChange={(value) => update({ paddingMode: value ?? '' })}
            />
          </Field>
          {draft.paddingMode === 'custom' && (
            <Field span={16} label="Padding scheme (JSON array)">
              <Input.TextArea
                aria-label="Padding scheme (JSON array)"
                rows={4}
                value={draft.paddingScheme}
                placeholder='["stop=8", "0=30-30"]'
                onChange={(event) => update({ paddingScheme: event.target.value })}
              />
            </Field>
          )}
        </Row>
      )}
      {draft.protocol === 'tuic' && (
        <Row gutter={12}>
          <Field span={8} label="TUIC heartbeat">
            <Input
              aria-label="TUIC heartbeat"
              value={draft.heartbeat}
              placeholder="10s"
              onChange={(event) => update({ heartbeat: event.target.value })}
            />
          </Field>
        </Row>
      )}

      <Typography.Text type="secondary">{t('pages.singbox.settingsJson')}</Typography.Text>
      <Input.TextArea
        aria-label={t('pages.singbox.settingsJson')}
        rows={4}
        value={draft.settings}
        onChange={(event) => update({ settings: event.target.value })}
      />
    </Space>
  );
}

export default function SingboxPage() {
  const { t } = useTranslation();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const { isMobile } = useMediaQuery();
  const [status, setStatus] = useState<SingboxStatus | null>(null);
  const [realityPublic, setRealityPublic] = useState('');
  const [templates, setTemplates] = useState<SingboxTLS[]>([]);
  const [tlsForm, setTlsForm] = useState<TLSForm | null>(null);
  const [tlsListOpen, setTlsListOpen] = useState(false);
  const [inbounds, setInbounds] = useState<SingboxInboundView[]>([]);
  const [protocols, setProtocols] = useState<ProtocolSpec[]>([]);
  const [draft, setDraft] = useState<InboundDraft | null>(null);
  const [clientInbound, setClientInbound] = useState<SingboxInboundView | null>(null);
  const [clients, setClients] = useState<SingboxClient[]>([]);
  const [configText, setConfigText] = useState<string | null>(null);
  const [logs, setLogs] = useState<string[] | null>(null);
  const [installVersion, setInstallVersion] = useState('');
  const [fetched, setFetched] = useState(false);
  const [loadFailed, setLoadFailed] = useState(false);
  const [search, setSearch] = useState('');
  const [protocolFilter, setProtocolFilter] = useState('all');
  const [enableFilter, setEnableFilter] = useState<'all' | 'enabled' | 'disabled'>('all');
  const [selectedRowKeys, setSelectedRowKeys] = useState<number[]>([]);
  const [sortState, setSortState] = useState<SingboxInboundSortState | null>(
    readSingboxInboundSort,
  );
  const [modal, modalContextHolder] = Modal.useModal();
  const { pending, busy, run, actionState } = usePendingAction();
  const [messageApi, messageContextHolder] = message.useMessage();
  const pageClass = `singbox-page ${isDark ? 'is-dark' : ''} ${isUltra ? 'is-ultra' : ''}`.trim();

  const loadStatus = useCallback(async () => {
    const msg = await HttpUtil.get<SingboxStatus>('/panel/api/singbox/status', undefined, {
      silent: true,
    });
    if (msg.success) setStatus(msg.obj);
    return msg.success;
  }, []);

  const loadInbounds = useCallback(async () => {
    const msg = await HttpUtil.get<SingboxInboundView[]>('/panel/api/singbox/inbounds', undefined, {
      silent: true,
    });
    if (msg.success && msg.obj) setInbounds(msg.obj);
    return msg.success;
  }, []);

  const loadTemplates = useCallback(async () => {
    const msg = await HttpUtil.get<SingboxTLS[]>('/panel/api/singbox/tls', undefined, {
      silent: true,
    });
    if (msg.success && msg.obj) setTemplates(msg.obj);
    return msg.success;
  }, []);

  const reload = useCallback(async () => {
    const [statusOk, inboundsOk, templatesOk, protocolsMsg] = await Promise.all([
      loadStatus(),
      loadInbounds(),
      loadTemplates(),
      HttpUtil.get<ProtocolSpec[]>('/panel/api/singbox/protocols', undefined, { silent: true }),
    ]);
    if (protocolsMsg.success && protocolsMsg.obj) setProtocols(protocolsMsg.obj);
    setLoadFailed(!statusOk || !inboundsOk || !templatesOk || !protocolsMsg.success);
    setFetched(true);
  }, [loadStatus, loadInbounds, loadTemplates]);

  const openTemplate = (template?: SingboxTLS) => {
    if (!template) {
      setTlsForm({
        ...emptyTLSForm(),
        certFile: status?.panelCertFile ?? '',
        keyFile: status?.panelKeyFile ?? '',
      });
      setTlsListOpen(false);
      return;
    }
    try {
      const server = JSON.parse(template.server || '{}');
      const client = JSON.parse(template.client || '{}');
      const reality = Boolean(server.reality?.enabled);
      setTlsForm({
        ...emptyTLSForm(),
        id: template.id,
        name: template.name,
        mode: reality ? 'reality' : 'tls',
        sni: server.server_name ?? '',
        alpn: server.alpn ?? ['h2', 'http/1.1'],
        certFile: server.certificate_path ?? '',
        keyFile: server.key_path ?? '',
        certMode:
          Array.isArray(server.certificate) && server.certificate.length ? 'content' : 'path',
        certContent: (server.certificate ?? []).join('\n'),
        keyContent: (server.key ?? []).join('\n'),
        disableSni: Boolean(client.disable_sni),
        allowInsecure: Boolean(client.insecure),
        echEnabled: Boolean(server.ech?.enabled),
        echKey: (server.ech?.key ?? []).join('\n'),
        echConfig: (client.ech?.config ?? []).join('\n'),
        handshakeServer: server.reality?.handshake?.server ?? 'www.microsoft.com',
        handshakePort: server.reality?.handshake?.server_port ?? 443,
        privateKey: server.reality?.private_key ?? '',
        publicKey: client.reality?.public_key ?? '',
        shortIds: (server.reality?.short_id ?? []).join(','),
        fingerprint: client.utls?.fingerprint ?? 'chrome',
        minVersion: server.min_version ?? '1.2',
        maxVersion: server.max_version ?? '1.3',
        cipherSuites: server.cipher_suites ?? [],
      });
      setTlsListOpen(false);
    } catch {
      messageApi.error(t('pages.ops.actionFailed'));
    }
  };

  const saveTemplate = async () => {
    if (!tlsForm || !tlsForm.name.trim()) return;
    const isReality = tlsForm.mode === 'reality';
    if (
      !isReality &&
      tlsForm.certMode === 'path' &&
      (!tlsForm.certFile.trim() || !tlsForm.keyFile.trim())
    ) {
      messageApi.warning(t('pages.singbox.certMissing'));
      return;
    }
    const shortIds = tlsForm.shortIds
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    const server = isReality
      ? {
          enabled: true,
          server_name: tlsForm.sni,
          alpn: tlsForm.alpn,
          min_version: tlsForm.minVersion,
          max_version: tlsForm.maxVersion,
          ...(tlsForm.cipherSuites.length ? { cipher_suites: tlsForm.cipherSuites } : {}),
          reality: {
            enabled: true,
            handshake: { server: tlsForm.handshakeServer, server_port: tlsForm.handshakePort },
            private_key: tlsForm.privateKey,
            short_id: shortIds,
          },
        }
      : {
          enabled: true,
          server_name: tlsForm.sni,
          alpn: tlsForm.alpn,
          min_version: tlsForm.minVersion,
          max_version: tlsForm.maxVersion,
          ...(tlsForm.cipherSuites.length ? { cipher_suites: tlsForm.cipherSuites } : {}),
          ...(tlsForm.certMode === 'content'
            ? {
                certificate: tlsForm.certContent.split('\n').filter(Boolean),
                key: tlsForm.keyContent.split('\n').filter(Boolean),
              }
            : { certificate_path: tlsForm.certFile, key_path: tlsForm.keyFile }),
          ...(tlsForm.echEnabled
            ? { ech: { enabled: true, key: tlsForm.echKey.split('\n').filter(Boolean) } }
            : {}),
        };
    const client = {
      enabled: true,
      server_name: tlsForm.sni,
      alpn: tlsForm.alpn,
      disable_sni: tlsForm.disableSni,
      insecure: tlsForm.allowInsecure,
      utls: { enabled: true, fingerprint: tlsForm.fingerprint },
      ...(tlsForm.echEnabled
        ? { ech: { enabled: true, config: tlsForm.echConfig.split('\n').filter(Boolean) } }
        : {}),
      ...(isReality
        ? { reality: { enabled: true, public_key: tlsForm.publicKey, short_id: shortIds[0] ?? '' } }
        : {}),
    };
    await run('tls-save', async () => {
      const msg = await HttpUtil.post<SingboxTLS>('/panel/api/singbox/tls', {
        ...(tlsForm.id ? { id: tlsForm.id } : {}),
        name: tlsForm.name,
        server: JSON.stringify(server),
        client: JSON.stringify(client),
      });
      if (msg.success) {
        setTlsForm(null);
        await loadTemplates();
        await loadInbounds();
      } else {
        messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
      }
    });
  };

  const randomSni = () => {
    if (!tlsForm) return;
    const hosts = [
      'www.microsoft.com',
      'www.bing.com',
      'www.apple.com',
      'www.cloudflare.com',
      'www.amazon.com',
    ];
    setTlsForm({ ...tlsForm, sni: hosts[Math.floor(Math.random() * hosts.length)] });
  };

  const generateEchKeyPair = async () => {
    if (!tlsForm) return;
    await run('ech-keys', async () => {
      const msg = await HttpUtil.post<{ key: string; config: string }>(
        '/panel/api/singbox/ech-keypair',
        { domain: tlsForm.sni || 'example.com' },
        { silent: true },
      );
      if (msg.success && msg.obj) {
        setTlsForm({
          ...tlsForm,
          echEnabled: true,
          echKey: msg.obj.key,
          echConfig: msg.obj.config,
        });
        messageApi.success(t('pages.singbox.generateEchDone'));
      } else {
        messageApi.error(msg.msg || t('pages.ops.actionFailed'));
      }
    });
  };

  const generateSelfSignedCertificate = async () => {
    if (!tlsForm) return;
    await run('self-signed', async () => {
      const domain =
        tlsForm.sni.trim() || `edge-${Math.random().toString(36).slice(2, 8)}.example.com`;
      const msg = await HttpUtil.post<{ cert: string; key: string }>(
        '/panel/api/singbox/self-signed-cert',
        { domain },
        { silent: true },
      );
      if (msg.success && msg.obj) {
        setTlsForm({
          ...tlsForm,
          certMode: 'content',
          certContent: msg.obj.cert,
          keyContent: msg.obj.key,
          sni: tlsForm.sni || domain,
        });
        messageApi.success(t('pages.singbox.selfSignedDone'));
      } else {
        messageApi.error(msg.msg || t('pages.ops.actionFailed'));
      }
    });
  };

  const generateTLSRealityKeys = async () => {
    await run('tls-reality-keys', async () => {
      const msg = await HttpUtil.get<{ privateKey: string; publicKey: string }>(
        '/panel/api/singbox/reality-keypair',
        undefined,
        { silent: true },
      );
      const pair = msg?.success ? msg.obj : undefined;
      if (pair) {
        setTlsForm((current) =>
          current
            ? { ...current, privateKey: pair.privateKey, publicKey: pair.publicKey }
            : current,
        );
      }
    });
  };

  const removeTemplate = async (row: SingboxTLS) => {
    await run(`tls-del-${row.id}`, async () => {
      const msg = await HttpUtil.post(`/panel/api/singbox/tls/del/${row.id}`);
      if (msg.success) await loadTemplates();
      else messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
    });
  };

  const loadClients = useCallback(async (inboundId: number) => {
    const msg = await HttpUtil.get<SingboxClient[]>(
      `/panel/api/singbox/inbounds/${inboundId}/clients`,
      undefined,
      { silent: true },
    );
    if (msg.success && msg.obj) setClients(msg.obj);
  }, []);

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- page data loads asynchronously
    void reload();
  }, [reload]);

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- client list loads asynchronously
    if (clientInbound) void loadClients(clientInbound.id);
  }, [clientInbound, loadClients]);

  const saveInbound = async () => {
    if (!draft) return;
    await run('inbound-save', async () => {
      const payload = { ...draft, enable: true };
      const url = draft.id
        ? `/panel/api/singbox/inbounds/update/${draft.id}`
        : '/panel/api/singbox/inbounds/add';
      const msg = await HttpUtil.post<SingboxInboundView>(url, payload);
      if (msg.success) {
        if (msg.obj) {
          const created = msg.obj;
          setInbounds((current) =>
            draft.id
              ? current.map((row) => (row.id === created.id ? created : row))
              : [...current.filter((row) => row.id !== created.id), created],
          );
        }
        setDraft(null);
        await loadInbounds();
        await loadStatus();
      } else {
        messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
      }
    });
  };

  const removeInbound = (row: SingboxInboundView) => {
    modal.confirm({
      title: t('pages.inbounds.deleteConfirmTitle', { remark: row.tag }),
      content: t('pages.inbounds.deleteConfirmContent'),
      okType: 'danger',
      onOk: async () => {
        await run(`inbound-del-${row.id}`, async () => {
          const msg = await HttpUtil.post(`/panel/api/singbox/inbounds/del/${row.id}`);
          if (msg.success) await loadInbounds();
        });
      },
    });
  };

  const toggleInbound = async (row: SingboxInboundView, enable: boolean) => {
    await run(`inbound-toggle-${row.id}`, async () => {
      const msg = await HttpUtil.post(`/panel/api/singbox/inbounds/enable/${row.id}`, { enable });
      if (msg.success) await loadInbounds();
    });
  };

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- clear selection when filters change
    setSelectedRowKeys([]);
  }, [search, protocolFilter, enableFilter]);

  const tlsNameFor = useCallback(
    (row: SingboxInboundView) => templates.find((item) => item.id === row.tlsId)?.name ?? '',
    [templates],
  );

  const compareText = useCallback(
    (a: string | undefined | null, b: string | undefined | null) =>
      (a || '').localeCompare(b || '', undefined, { numeric: true, sensitivity: 'base' }),
    [],
  );

  const protocolFilterOptions = useMemo(() => {
    const names = new Set(inbounds.map((item) => item.protocol));
    protocols.forEach((item) => names.add(item.name));
    return [...names].filter(Boolean).sort();
  }, [inbounds, protocols]);

  const visibleInbounds = useMemo(() => {
    const query = search.trim().toLowerCase();
    return inbounds.filter((row) => {
      if (protocolFilter !== 'all' && row.protocol !== protocolFilter) return false;
      if (enableFilter !== 'all' && row.enable !== (enableFilter === 'enabled')) return false;
      if (!query) return true;
      return [
        row.tag,
        row.protocol,
        row.listen,
        String(row.port),
        row.frontDomain,
        tlsNameFor(row),
      ].some((value) => value.toLowerCase().includes(query));
    });
  }, [inbounds, search, protocolFilter, enableFilter, tlsNameFor]);

  const sortedInbounds = useMemo(() => {
    if (!sortState) return visibleInbounds;
    const direction = sortState.order === 'ascend' ? 1 : -1;
    const value = (row: SingboxInboundView) => {
      switch (sortState.columnKey) {
        case 'tag':
          return row.tag;
        case 'protocol':
          return row.protocol;
        case 'listen':
          return row.port;
        case 'frontDomain':
          return row.frontDomain;
        case 'tls':
          return tlsNameFor(row);
        case 'clientCount':
          return row.clientCount;
        default:
          return '';
      }
    };
    return [...visibleInbounds].sort((a, b) => {
      const left = value(a);
      const right = value(b);
      const result =
        typeof left === 'number' && typeof right === 'number'
          ? left - right
          : compareText(String(left), String(right));
      return result * direction;
    });
  }, [visibleInbounds, sortState, tlsNameFor, compareText]);

  const allSelected =
    visibleInbounds.length > 0 && visibleInbounds.every((row) => selectedRowKeys.includes(row.id));
  const someSelected =
    !allSelected && visibleInbounds.some((row) => selectedRowKeys.includes(row.id));

  const selectAll = (checked: boolean) => {
    setSelectedRowKeys(checked ? visibleInbounds.map((row) => row.id) : []);
  };

  const resetSort = () => {
    setSortState(null);
    writeSingboxInboundSort(null);
  };

  const bulkSetEnable = (enable: boolean) => {
    if (selectedRowKeys.length === 0) return;
    modal.confirm({
      title: t(
        enable ? 'pages.singbox.bulkEnableConfirmTitle' : 'pages.singbox.bulkDisableConfirmTitle',
        {
          count: selectedRowKeys.length,
        },
      ),
      content: t(
        enable
          ? 'pages.singbox.bulkEnableConfirmContent'
          : 'pages.singbox.bulkDisableConfirmContent',
      ),
      onOk: async () => {
        await run('inbound-bulk-enable', async () => {
          const msg = await HttpUtil.post('/panel/api/singbox/inbounds/bulk/enable', {
            ids: selectedRowKeys,
            enable,
          });
          if (msg.success) {
            const result = msg.obj as SingboxBulkResult | undefined;
            setSelectedRowKeys([]);
            await loadInbounds();
            if (result?.missing?.length) {
              messageApi.warning(t('pages.singbox.bulkMissing', { count: result.missing.length }));
            }
          } else {
            messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
          }
        });
      },
    });
  };

  const bulkDelete = () => {
    if (selectedRowKeys.length === 0) return;
    modal.confirm({
      title: t('pages.inbounds.bulkDeleteConfirmTitle', { count: selectedRowKeys.length }),
      content: t('pages.inbounds.bulkDeleteConfirmContent'),
      okType: 'danger',
      onOk: async () => {
        await run('inbound-bulk-del', async () => {
          const msg = await HttpUtil.post('/panel/api/singbox/inbounds/bulk/del', {
            ids: selectedRowKeys,
          });
          if (msg.success) {
            const result = msg.obj as SingboxBulkResult | undefined;
            setSelectedRowKeys([]);
            await loadInbounds();
            if (result?.missing?.length) {
              messageApi.warning(t('pages.singbox.bulkMissing', { count: result.missing.length }));
            }
          } else {
            messageApi.error(msg.msg ?? t('pages.ops.actionFailed'));
          }
        });
      },
    });
  };

  const columns: ColumnsType<SingboxInboundView> = [
    {
      title: t('pages.singbox.tag'),
      dataIndex: 'tag',
      key: 'tag',
      sorter: (a, b) => compareText(a.tag, b.tag),
      render: (value: string) => <Typography.Text code>{value}</Typography.Text>,
    },
    {
      title: t('protocol'),
      dataIndex: 'protocol',
      key: 'protocol',
      sorter: (a, b) => compareText(a.protocol, b.protocol),
      render: (value: string) => <Tag>{value}</Tag>,
    },
    {
      title: t('pages.singbox.listen'),
      key: 'listen',
      sorter: (a, b) => a.port - b.port,
      render: (_, row) => `${row.listen || '0.0.0.0'}:${row.port}`,
    },
    {
      title: t('pages.singbox.frontDomain'),
      dataIndex: 'frontDomain',
      key: 'frontDomain',
      sorter: (a, b) => compareText(a.frontDomain, b.frontDomain),
      render: (value: string) => value || '—',
    },
    {
      title: t('pages.singbox.tls'),
      key: 'tls',
      sorter: (a, b) => compareText(tlsNameFor(a), tlsNameFor(b)),
      render: (_: unknown, row: SingboxInboundView) => tlsNameFor(row) || '—',
    },
    {
      title: t('clients'),
      dataIndex: 'clientCount',
      key: 'clientCount',
      sorter: (a, b) => a.clientCount - b.clientCount,
    },
    {
      title: t('pages.inbounds.traffic'),
      key: 'traffic',
      sorter: (a, b) => a.up + a.down - (b.up + b.down),
      render: (_, row) =>
        `↑ ${SizeFormatter.sizeFormat(row.up)} / ↓ ${SizeFormatter.sizeFormat(row.down)}`,
    },
    {
      title: t('enable'),
      dataIndex: 'enable',
      render: (value: boolean, row) => (
        <Switch
          aria-label={`${t('enable')} ${row.tag}`}
          checked={value}
          loading={pending === `inbound-toggle-${row.id}`}
          disabled={busy && pending !== `inbound-toggle-${row.id}`}
          onChange={(checked) => void toggleInbound(row, checked)}
        />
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
          <Button
            size="small"
            danger
            {...actionState(`inbound-del-${row.id}`)}
            onClick={() => void removeInbound(row)}
          >
            {t('delete')}
          </Button>
        </Space>
      ),
    },
  ];

  const tableColumns = columns.map((column) =>
    column.sorter
      ? {
          ...column,
          sortOrder: sortState && sortState.columnKey === column.key ? sortState.order : null,
        }
      : column,
  );

  const clientColumns: ColumnsType<SingboxClient> = [
    { title: t('pages.singbox.name'), dataIndex: 'name' },
    {
      title: t('pages.inbounds.flow'),
      dataIndex: 'flow',
      render: (value: string, row: SingboxClient) => (
        <Select
          aria-label={`${t('pages.inbounds.flow')} ${row.name}`}
          size="small"
          value={value || ''}
          style={{ width: 160 }}
          options={[
            { value: '', label: 'none' },
            { value: 'xtls-rprx-vision', label: 'xtls-rprx-vision' },
          ]}
          onChange={(next) => void updateClientFlow(row, next)}
        />
      ),
    },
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
          <Button
            size="small"
            danger
            {...actionState(`client-del-${row.id}`)}
            onClick={() => void removeClient(row)}
          >
            {t('delete')}
          </Button>
        </Space>
      ),
    },
  ];

  const updateClientFlow = async (row: SingboxClient, flow: string) => {
    await run(`client-flow-${row.id}`, async () => {
      const msg = await HttpUtil.post(`/panel/api/singbox/clients/update/${row.id}`, {
        ...row,
        flow,
      });
      if (msg.success) {
        setClients((current) =>
          current.map((item) => (item.id === row.id ? { ...item, flow } : item)),
        );
      }
    });
  };

  const generateRealityKeys = async () => {
    await run('reality-keys', async () => {
      const msg = await HttpUtil.get<{ privateKey: string; publicKey: string }>(
        '/panel/api/singbox/reality-keypair',
        undefined,
        { silent: true },
      );
      const pair = msg?.success ? msg.obj : undefined;
      if (pair) {
        setRealityPublic(pair.publicKey);
        setDraft((current) =>
          current ? { ...current, realityPrivateKey: pair.privateKey } : current,
        );
      }
    });
  };

  const coreAction = async (action: 'restart' | 'stop') => {
    await run(action, async () => {
      const msg = await HttpUtil.post(`/panel/api/ops/cores/sing-box/${action}`);
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await loadStatus();
    });
  };

  const installCore = async () => {
    await run('install', async () => {
      const msg = await HttpUtil.post('/panel/api/singbox/install', {
        version: installVersion,
        force: false,
      });
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await loadStatus();
      await loadInbounds();
    });
  };

  const applyConfig = async () => {
    await run('apply', async () => {
      const msg = await HttpUtil.post('/panel/api/singbox/apply');
      if (msg?.success) messageApi.success(t('pages.ops.actionDone'));
      else messageApi.error(msg?.msg ?? t('pages.ops.actionFailed'));
      await loadStatus();
    });
  };

  const openConfig = async () => {
    await run('config', async () => {
      const msg = await HttpUtil.get<string>('/panel/api/singbox/config', undefined, {
        silent: true,
      });
      setConfigText(typeof msg.obj === 'string' ? msg.obj : '');
    });
  };

  const openLogs = async () => {
    await run('logs', async () => {
      const msg = await HttpUtil.get<string[]>('/panel/api/singbox/logs', undefined, {
        silent: true,
      });
      setLogs(msg.obj ?? []);
    });
  };

  const removeClient = async (row: SingboxClient) => {
    await run(`client-del-${row.id}`, async () => {
      await HttpUtil.post(`/panel/api/singbox/clients/del/${row.id}`);
      if (clientInbound) await loadClients(clientInbound.id);
    });
  };

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {modalContextHolder}
      {messageContextHolder}
      <Layout className={pageClass}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content className="content-area">
            <div className="card-toolbar" style={{ marginBottom: 12 }}>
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
                Sing-box ·{' '}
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
            </div>
            <Card
              size="small"
              title={t('menu.singbox')}
              extra={
                <Space>
                  <Input
                    aria-label={t('pages.singbox.version')}
                    style={{ width: 130 }}
                    placeholder={t('pages.singbox.version')}
                    value={installVersion}
                    onChange={(event) => setInstallVersion(event.target.value)}
                  />
                  <Button
                    icon={<ReloadOutlined aria-hidden />}
                    {...actionState('install')}
                    onClick={() => void installCore()}
                  >
                    {t('install')}
                  </Button>
                  <Button
                    icon={<SettingOutlined aria-hidden />}
                    {...actionState('apply')}
                    onClick={() => void applyConfig()}
                  >
                    {t('pages.singbox.apply')}
                  </Button>
                  <Button {...actionState('config')} onClick={() => void openConfig()}>
                    {t('pages.singbox.config')}
                  </Button>
                  <Button {...actionState('logs')} onClick={() => void openLogs()}>
                    {t('pages.singbox.logs')}
                  </Button>
                </Space>
              }
            >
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
                        onClick={() => void run('reload', reload)}
                      >
                        {t('refresh')}
                      </Button>
                    }
                  />
                ) : (
                  <>
                    {status && (
                      <Alert
                        style={{ marginBottom: 16 }}
                        type={status.running ? 'success' : 'warning'}
                        showIcon
                        message={
                          status.running
                            ? `${t('pages.singbox.running')} · ${status.version || 'sing-box'} · pid ${status.pid}`
                            : status.installed
                              ? status.configured === false
                                ? t('pages.singbox.configMissing')
                                : t('pages.singbox.stopped')
                              : t('pages.singbox.notInstalled')
                        }
                        description={
                          <Space direction="vertical" size={0}>
                            <Typography.Text type="secondary">{status.configPath}</Typography.Text>
                            {status.lastError && (
                              <Typography.Text type="danger">{status.lastError}</Typography.Text>
                            )}
                          </Space>
                        }
                      />
                    )}
                    <div className="card-toolbar" style={{ marginBottom: 12 }}>
                      <Button
                        type="primary"
                        icon={<PlusOutlined aria-hidden />}
                        onClick={() => setDraft(emptyDraft())}
                      >
                        {t('pages.singbox.addInbound')}
                      </Button>
                      <Button
                        icon={<SettingOutlined aria-hidden />}
                        onClick={() => setTlsListOpen(true)}
                      >
                        {t('pages.singbox.tls')}
                      </Button>
                      <Input
                        allowClear
                        prefix={<SearchOutlined aria-hidden />}
                        placeholder={t('search')}
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                        style={{ maxWidth: isMobile ? 140 : 220 }}
                        aria-label={t('search')}
                      />
                      <Select
                        value={protocolFilter}
                        onChange={setProtocolFilter}
                        style={{ minWidth: isMobile ? 100 : 140 }}
                        aria-label={t('pages.singbox.protocolFilter')}
                        options={[
                          { value: 'all', label: t('pages.singbox.allProtocols') },
                          ...protocolFilterOptions.map((name) => ({ value: name, label: name })),
                        ]}
                      />
                      <Select
                        value={enableFilter}
                        onChange={(value) => setEnableFilter(value)}
                        style={{ minWidth: isMobile ? 100 : 130 }}
                        aria-label={t('pages.singbox.enableFilter')}
                        options={[
                          { value: 'all', label: t('pages.singbox.allStatuses') },
                          { value: 'enabled', label: t('enable') },
                          { value: 'disabled', label: t('pages.singbox.disabled') },
                        ]}
                      />
                      {sortState !== null && (
                        <Button
                          size="small"
                          icon={<ReloadOutlined aria-hidden />}
                          onClick={resetSort}
                        >
                          {t('pages.inbounds.resetSortOrder')}
                        </Button>
                      )}
                      {selectedRowKeys.length > 0 && (
                        <>
                          <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                            {t('pages.inbounds.selectedCount', { count: selectedRowKeys.length })}
                          </Tag>
                          <Button
                            size="small"
                            {...actionState('inbound-bulk-enable')}
                            onClick={() => bulkSetEnable(true)}
                          >
                            {t('pages.singbox.bulkEnable')}
                          </Button>
                          <Button
                            size="small"
                            {...actionState('inbound-bulk-enable')}
                            onClick={() => bulkSetEnable(false)}
                          >
                            {t('pages.singbox.bulkDisable')}
                          </Button>
                          <Button
                            size="small"
                            danger
                            {...actionState('inbound-bulk-del')}
                            onClick={bulkDelete}
                          >
                            {t('pages.singbox.bulkDelete')}
                          </Button>
                        </>
                      )}
                    </div>
                    {isMobile ? (
                      <div className="inbound-cards">
                        {visibleInbounds.length === 0 ? (
                          <div className="card-empty">{t('noData')}</div>
                        ) : (
                          <>
                            <div className="card-bulk-bar">
                              <Checkbox
                                checked={allSelected}
                                indeterminate={someSelected}
                                onChange={(event) => selectAll(event.target.checked)}
                              >
                                {t('pages.inbounds.selectAll')}
                              </Checkbox>
                              {selectedRowKeys.length > 0 && (
                                <span className="bulk-count">{selectedRowKeys.length}</span>
                              )}
                            </div>
                            {sortedInbounds.map((row) => (
                              <div
                                className={`inbound-card${selectedRowKeys.includes(row.id) ? ' is-selected' : ''}`}
                                key={row.id}
                              >
                                <div className="card-head">
                                  <Checkbox
                                    checked={selectedRowKeys.includes(row.id)}
                                    onChange={(event) =>
                                      setSelectedRowKeys((current) =>
                                        event.target.checked
                                          ? [...current, row.id]
                                          : current.filter((id) => id !== row.id),
                                      )
                                    }
                                  />
                                  <span className="card-id">#{row.id}</span>
                                  <span className="tag-name">
                                    <span className="inbound-remark">{row.tag}</span>
                                  </span>
                                  <div className="card-actions">
                                    <Switch
                                      aria-label={`${t('enable')} ${row.tag}`}
                                      checked={row.enable}
                                      loading={pending === `inbound-toggle-${row.id}`}
                                      disabled={busy && pending !== `inbound-toggle-${row.id}`}
                                      onChange={(checked) => void toggleInbound(row, checked)}
                                    />
                                  </div>
                                </div>
                                <div className="singbox-inbound-meta">
                                  <Tag>{row.protocol}</Tag>
                                  <span>{`${row.listen || '0.0.0.0'}:${row.port}`}</span>
                                  <span>{row.frontDomain || '—'}</span>
                                  <span>{tlsNameFor(row) || '—'}</span>
                                  <span>
                                    ↑ {SizeFormatter.sizeFormat(row.up)} / ↓{' '}
                                    {SizeFormatter.sizeFormat(row.down)}
                                  </span>
                                  <span>
                                    {t('clients')}: {row.clientCount}
                                  </span>
                                </div>
                                <div className="singbox-inbound-actions">
                                  <Button size="small" onClick={() => setClientInbound(row)}>
                                    {t('clients')}
                                  </Button>
                                  <Button
                                    size="small"
                                    onClick={() => setDraft({ ...emptyDraft(), ...row })}
                                  >
                                    {t('edit')}
                                  </Button>
                                  <Button
                                    size="small"
                                    danger
                                    {...actionState(`inbound-del-${row.id}`)}
                                    onClick={() => void removeInbound(row)}
                                  >
                                    {t('delete')}
                                  </Button>
                                </div>
                              </div>
                            ))}
                          </>
                        )}
                      </div>
                    ) : (
                      <Table
                        rowKey="id"
                        size="small"
                        columns={tableColumns}
                        dataSource={visibleInbounds}
                        rowSelection={{
                          selectedRowKeys,
                          onChange: (keys) => setSelectedRowKeys(keys.map(Number)),
                        }}
                        onChange={(_pagination, _filters, sorter, extra) => {
                          if (extra.action !== 'sort') return;
                          const one = Array.isArray(sorter) ? sorter[0] : sorter;
                          const next =
                            one?.order && one.columnKey != null
                              ? { columnKey: String(one.columnKey), order: one.order }
                              : null;
                          setSortState(next);
                          writeSingboxInboundSort(next);
                        }}
                        pagination={false}
                      />
                    )}
                  </>
                )}
              </Spin>
            </Card>
          </Layout.Content>
        </Layout>
      </Layout>

      <Modal
        open={draft !== null}
        title={draft?.id ? t('edit') : t('pages.singbox.addInbound')}
        width={760}
        onCancel={() => setDraft(null)}
        onOk={() => void saveInbound()}
        confirmLoading={pending === 'inbound-save'}
        okButtonProps={{ disabled: busy && pending !== 'inbound-save' }}
        cancelButtonProps={{ disabled: busy }}
      >
        {draft && (
          <InboundForm
            draft={draft}
            onChange={setDraft}
            protocols={protocols}
            templates={templates}
            status={status}
            realityPublic={realityPublic}
            onGenerateRealityKeys={() => void generateRealityKeys()}
          />
        )}
      </Modal>

      <Modal
        open={clientInbound !== null}
        title={`${t('clients')} · ${clientInbound?.tag ?? ''}`}
        width={820}
        footer={null}
        onCancel={() => setClientInbound(null)}
      >
        <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 12 }}>
          {t('pages.singbox.clientsFromPanel')}
        </Typography.Text>
        <Table
          rowKey="id"
          size="small"
          columns={clientColumns}
          dataSource={clients}
          pagination={false}
        />
      </Modal>

      <Modal
        open={configText !== null}
        width={900}
        title={t('pages.singbox.config')}
        footer={null}
        onCancel={() => setConfigText(null)}
      >
        <Input.TextArea
          aria-label={t('pages.singbox.config')}
          rows={24}
          value={configText ?? ''}
          readOnly
        />
      </Modal>

      <Modal
        open={logs !== null}
        width={900}
        title={t('pages.singbox.logs')}
        footer={null}
        onCancel={() => setLogs(null)}
      >
        <Input.TextArea
          aria-label={t('pages.singbox.logs')}
          rows={24}
          value={(logs ?? []).join('\n')}
          readOnly
        />
      </Modal>
      <Modal
        open={tlsListOpen}
        title={t('pages.singbox.tls')}
        width={720}
        footer={null}
        onCancel={() => setTlsListOpen(false)}
      >
        <Space direction="vertical" style={{ width: '100%' }}>
          <Button type="primary" icon={<PlusOutlined aria-hidden />} onClick={() => openTemplate()}>
            {t('pages.singbox.addInbound')}
          </Button>
          <Table
            rowKey="id"
            size="small"
            dataSource={templates}
            pagination={false}
            columns={[
              { title: t('pages.singbox.name'), dataIndex: 'name' },
              {
                title: '',
                key: 'actions',
                render: (_: unknown, row: SingboxTLS) => (
                  <Space>
                    <Button size="small" onClick={() => openTemplate(row)}>
                      {t('edit')}
                    </Button>
                    <Button
                      size="small"
                      danger
                      {...actionState(`tls-del-${row.id}`)}
                      onClick={() => void removeTemplate(row)}
                    >
                      {t('delete')}
                    </Button>
                  </Space>
                ),
              },
            ]}
          />
        </Space>
      </Modal>

      <Modal
        open={tlsForm !== null}
        title={t('pages.singbox.tls')}
        width={760}
        onCancel={() => setTlsForm(null)}
        onOk={() => void saveTemplate()}
        confirmLoading={pending === 'tls-save'}
        okButtonProps={{ disabled: busy && pending !== 'tls-save' }}
        cancelButtonProps={{ disabled: busy }}
      >
        {tlsForm && (
          <Space direction="vertical" style={{ width: '100%' }}>
            <Input
              aria-label={t('pages.singbox.name')}
              placeholder={t('pages.singbox.name')}
              value={tlsForm.name}
              onChange={(event) => setTlsForm({ ...tlsForm, name: event.target.value })}
            />
            <Tabs
              activeKey={tlsForm.mode}
              onChange={(mode) => setTlsForm({ ...tlsForm, mode: mode as 'tls' | 'reality' })}
              items={[
                {
                  key: 'tls',
                  label: 'TLS',
                  children: (
                    <Space direction="vertical" style={{ width: '100%' }}>
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          aria-label={t('pages.singbox.sni')}
                          placeholder={t('pages.singbox.sni')}
                          value={tlsForm.sni}
                          onChange={(event) => setTlsForm({ ...tlsForm, sni: event.target.value })}
                        />
                        <Button onClick={randomSni}>{t('pages.singbox.randomSni')}</Button>
                      </Space.Compact>
                      <Select
                        aria-label={t('pages.singbox.alpn')}
                        mode="multiple"
                        tagRender={selectTagRender}
                        style={{ width: '100%' }}
                        placeholder={t('pages.singbox.alpn')}
                        value={tlsForm.alpn}
                        options={['h3', 'h2', 'http/1.1'].map((value) => ({ value, label: value }))}
                        onChange={(values) => setTlsForm({ ...tlsForm, alpn: values })}
                      />
                      <Select
                        aria-label="Certificate source"
                        style={{ width: '100%' }}
                        value={
                          tlsForm.certMode === 'content'
                            ? 'content'
                            : tlsForm.certFile && tlsForm.certFile === status?.panelCertFile
                              ? 'panel'
                              : 'path'
                        }
                        options={[
                          {
                            value: 'panel',
                            label: t('pages.singbox.certProviderPanel'),
                            disabled: !status?.panelCertFile,
                          },
                          { value: 'path', label: t('pages.singbox.certPathMode') },
                          { value: 'content', label: t('pages.singbox.certContentMode') },
                          { value: 'selfsigned', label: t('pages.singbox.certProviderSelfSigned') },
                        ]}
                        onChange={(value) => {
                          if (value === 'panel') {
                            if (!status?.panelCertFile) {
                              messageApi.warning(t('pages.singbox.noPanelCert'));
                              return;
                            }
                            setTlsForm({
                              ...tlsForm,
                              certMode: 'path',
                              certFile: status.panelCertFile,
                              keyFile: status.panelKeyFile ?? '',
                            });
                            return;
                          }
                          if (value === 'selfsigned') {
                            setTlsForm({ ...tlsForm, certMode: 'content' });
                            void generateSelfSignedCertificate();
                            return;
                          }
                          setTlsForm({ ...tlsForm, certMode: value as 'path' | 'content' });
                        }}
                      />
                      {!status?.panelCertFile && (
                        <Typography.Text type="secondary">
                          {t('pages.singbox.noPanelCertHint')}
                        </Typography.Text>
                      )}
                      {tlsForm.certMode === 'path' ? (
                        <>
                          <Input
                            aria-label={t('pages.singbox.certFile')}
                            placeholder={t('pages.singbox.certFile')}
                            value={tlsForm.certFile}
                            onChange={(event) =>
                              setTlsForm({ ...tlsForm, certFile: event.target.value })
                            }
                          />
                          <Input
                            aria-label={t('pages.singbox.keyFile')}
                            placeholder={t('pages.singbox.keyFile')}
                            value={tlsForm.keyFile}
                            onChange={(event) =>
                              setTlsForm({ ...tlsForm, keyFile: event.target.value })
                            }
                          />
                          <Button
                            size="small"
                            onClick={() =>
                              setTlsForm({
                                ...tlsForm,
                                certFile: status?.panelCertFile ?? '',
                                keyFile: status?.panelKeyFile ?? '',
                              })
                            }
                          >
                            {t('pages.singbox.usePanelCert')}
                          </Button>
                        </>
                      ) : (
                        <>
                          <Input.TextArea
                            aria-label={t('pages.singbox.certContent')}
                            rows={4}
                            placeholder={t('pages.singbox.certContent')}
                            value={tlsForm.certContent}
                            onChange={(event) =>
                              setTlsForm({ ...tlsForm, certContent: event.target.value })
                            }
                          />
                          <Input.TextArea
                            aria-label={t('pages.singbox.keyContent')}
                            rows={4}
                            placeholder={t('pages.singbox.keyContent')}
                            value={tlsForm.keyContent}
                            onChange={(event) =>
                              setTlsForm({ ...tlsForm, keyContent: event.target.value })
                            }
                          />
                          <Button
                            {...actionState('self-signed')}
                            onClick={() => void generateSelfSignedCertificate()}
                          >
                            {t('pages.singbox.generateSelfSigned')}
                          </Button>
                        </>
                      )}
                      <Collapse
                        ghost
                        items={[
                          {
                            key: 'tlsOptions',
                            label: t('pages.singbox.tlsOptions'),
                            children: (
                              <Space direction="vertical" style={{ width: '100%' }}>
                                <Space>
                                  <Switch
                                    aria-label={t('pages.singbox.disableSni')}
                                    checked={tlsForm.disableSni}
                                    onChange={(checked) =>
                                      setTlsForm({ ...tlsForm, disableSni: checked })
                                    }
                                  />
                                  <Typography.Text>{t('pages.singbox.disableSni')}</Typography.Text>
                                </Space>
                                <Space>
                                  <Switch
                                    aria-label={t('pages.singbox.allowInsecure')}
                                    checked={tlsForm.allowInsecure}
                                    onChange={(checked) =>
                                      setTlsForm({ ...tlsForm, allowInsecure: checked })
                                    }
                                  />
                                  <Typography.Text>
                                    {t('pages.singbox.allowInsecure')}
                                  </Typography.Text>
                                </Space>
                                <Space>
                                  <Switch
                                    aria-label={t('pages.singbox.ech')}
                                    checked={tlsForm.echEnabled}
                                    onChange={(checked) =>
                                      setTlsForm({ ...tlsForm, echEnabled: checked })
                                    }
                                  />
                                  <Typography.Text>{t('pages.singbox.ech')}</Typography.Text>
                                </Space>
                                <Space>
                                  <Typography.Text>
                                    {t('pages.singbox.tlsMinVersion')}
                                  </Typography.Text>
                                  <Select
                                    aria-label={t('pages.singbox.tlsMinVersion')}
                                    style={{ width: 120 }}
                                    value={tlsForm.minVersion}
                                    options={['1.0', '1.1', '1.2', '1.3'].map((value) => ({
                                      value,
                                      label: value,
                                    }))}
                                    onChange={(value) =>
                                      setTlsForm({ ...tlsForm, minVersion: value })
                                    }
                                  />
                                </Space>
                                <Space>
                                  <Typography.Text>
                                    {t('pages.singbox.tlsMaxVersion')}
                                  </Typography.Text>
                                  <Select
                                    aria-label={t('pages.singbox.tlsMaxVersion')}
                                    style={{ width: 120 }}
                                    value={tlsForm.maxVersion}
                                    options={['1.0', '1.1', '1.2', '1.3'].map((value) => ({
                                      value,
                                      label: value,
                                    }))}
                                    onChange={(value) =>
                                      setTlsForm({ ...tlsForm, maxVersion: value })
                                    }
                                  />
                                </Space>
                                <Space direction="vertical" style={{ width: '100%' }}>
                                  <Typography.Text>
                                    {t('pages.singbox.cipherSuites')}
                                  </Typography.Text>
                                  <Select
                                    aria-label={t('pages.singbox.cipherSuites')}
                                    mode="multiple"
                                    tagRender={selectTagRender}
                                    style={{ width: '100%' }}
                                    value={tlsForm.cipherSuites}
                                    options={[
                                      'TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256',
                                      'TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256',
                                      'TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384',
                                      'TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384',
                                      'TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256',
                                      'TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256',
                                    ].map((value) => ({ value, label: value }))}
                                    onChange={(values) =>
                                      setTlsForm({ ...tlsForm, cipherSuites: values })
                                    }
                                  />
                                </Space>
                                <Space>
                                  <Typography.Text>
                                    {t('pages.singbox.fingerprint')}
                                  </Typography.Text>
                                  <Select
                                    aria-label={t('pages.singbox.fingerprint')}
                                    style={{ width: 160 }}
                                    value={tlsForm.fingerprint}
                                    options={['chrome', 'firefox', 'safari', 'edge', 'random'].map(
                                      (value) => ({
                                        value,
                                        label: value,
                                      }),
                                    )}
                                    onChange={(value) =>
                                      setTlsForm({ ...tlsForm, fingerprint: value })
                                    }
                                  />
                                </Space>
                                {tlsForm.echEnabled && (
                                  <>
                                    <Input.TextArea
                                      aria-label={t('pages.singbox.echServerKey')}
                                      rows={3}
                                      placeholder={t('pages.singbox.echServerKey')}
                                      value={tlsForm.echKey}
                                      onChange={(event) =>
                                        setTlsForm({ ...tlsForm, echKey: event.target.value })
                                      }
                                    />
                                    <Input.TextArea
                                      aria-label={t('pages.singbox.echClientConfig')}
                                      rows={3}
                                      placeholder={t('pages.singbox.echClientConfig')}
                                      value={tlsForm.echConfig}
                                      onChange={(event) =>
                                        setTlsForm({ ...tlsForm, echConfig: event.target.value })
                                      }
                                    />
                                    <Button
                                      {...actionState('ech-keys')}
                                      onClick={() => void generateEchKeyPair()}
                                    >
                                      {t('pages.singbox.generateEch')}
                                    </Button>
                                  </>
                                )}
                              </Space>
                            ),
                          },
                        ]}
                      />
                    </Space>
                  ),
                },
                {
                  key: 'reality',
                  label: 'Reality',
                  children: (
                    <Space direction="vertical" style={{ width: '100%' }}>
                      <Input
                        aria-label={t('pages.singbox.sni')}
                        placeholder={t('pages.singbox.sni')}
                        value={tlsForm.sni}
                        onChange={(event) => setTlsForm({ ...tlsForm, sni: event.target.value })}
                      />
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          aria-label={t('pages.singbox.realityDest')}
                          placeholder={t('pages.singbox.realityDest')}
                          value={tlsForm.handshakeServer}
                          onChange={(event) =>
                            setTlsForm({ ...tlsForm, handshakeServer: event.target.value })
                          }
                        />
                        <InputNumber
                          aria-label="Handshake port"
                          style={{ width: 120 }}
                          value={tlsForm.handshakePort}
                          onChange={(value) =>
                            setTlsForm({ ...tlsForm, handshakePort: Number(value ?? 443) })
                          }
                        />
                      </Space.Compact>
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          aria-label={t('pages.singbox.realityPrivateKey')}
                          placeholder={t('pages.singbox.realityPrivateKey')}
                          value={tlsForm.privateKey}
                          onChange={(event) =>
                            setTlsForm({ ...tlsForm, privateKey: event.target.value })
                          }
                        />
                        <Button
                          icon={<SyncOutlined aria-hidden />}
                          {...actionState('tls-reality-keys')}
                          onClick={() => void generateTLSRealityKeys()}
                        />
                      </Space.Compact>
                      <Input
                        aria-label={t('pages.singbox.realityPublicKey')}
                        readOnly
                        placeholder={t('pages.singbox.realityPublicKey')}
                        value={tlsForm.publicKey}
                      />
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          aria-label={t('pages.singbox.realityShortIds')}
                          placeholder={t('pages.singbox.realityShortIds')}
                          value={tlsForm.shortIds}
                          onChange={(event) =>
                            setTlsForm({ ...tlsForm, shortIds: event.target.value })
                          }
                        />
                        <Button
                          icon={<SyncOutlined aria-hidden />}
                          onClick={() => setTlsForm({ ...tlsForm, shortIds: randomHex(16) })}
                        />
                      </Space.Compact>
                      <Select
                        aria-label={t('pages.singbox.fingerprint')}
                        style={{ width: '100%' }}
                        value={tlsForm.fingerprint}
                        options={['chrome', 'firefox', 'safari', 'edge', 'random'].map((value) => ({
                          value,
                          label: value,
                        }))}
                        onChange={(value) => setTlsForm({ ...tlsForm, fingerprint: value })}
                      />
                    </Space>
                  ),
                },
              ]}
            />
          </Space>
        )}
      </Modal>
    </ConfigProvider>
  );
}
