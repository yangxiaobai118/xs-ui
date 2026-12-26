import type { OpenVPNStatus } from '@/schemas/xray';

export type OutboundOpenVPNStatus =
  | OpenVPNStatus
  | { state: 'disabled' | 'notApplied'; error?: undefined };

export interface OutboundRow {
  key: number;
  tag?: string;
  protocol?: string;
  streamSettings?: { network?: string; security?: string };
  settings?: Record<string, unknown>;
  openvpnStatus?: OutboundOpenVPNStatus;
}
