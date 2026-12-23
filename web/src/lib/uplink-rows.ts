import type {
  DashboardUplink,
  FailoverStatus,
  MACPolicy,
  Sta,
  USBTetherStatus,
  WiFiSummary,
} from './api/gen';
import type { Uplink } from './failover';
import { m } from './paraglide/messages.js';
import type { SourceState } from './topology';
import { sourceKind, stateLabel } from './topology-labels';
import type { StatusKind } from './ui/status';
import { boundLinkMissing, driverState, phoneLabel } from './usbtether';
import { bandLabel, macModeLabel, signalLabel } from './wifi';

// What one row of the uplinks list says. Several reads describe an uplink (dashboard stream, WiFi
// status, USB tethering, failover) and can disagree for a moment; the rules for that are here.

export type RowStatus = { kind: StatusKind; text: string };
export type UplinkRow = {
  label: string;
  description?: string;
  status?: RowStatus;
  action?: 'disconnect' | 'connect' | 'use' | 'stop' | 'setup' | 'choose';
};

export type RowInput = {
  state: SourceState;
  /** The dashboard stream's record of this uplink. */
  live?: DashboardUplink;
  /** The stream's last read failed: its facts are the last known ones. */
  stale?: boolean;
  /** Whether the default route is known; without it "standby" is only a guess. */
  routeKnown?: boolean;
  failover?: FailoverStatus;
};

const join = (parts: (string | null | undefined | false)[]) =>
  parts.filter(Boolean).join(' · ') || undefined;

const facts = (known: (string | null | undefined)[], stale = false) => {
  const text = join(known);
  return text && stale ? `${text} · ${m.load_stale()}` : text;
};

/** The STA Travo manages, or undefined: STAs made elsewhere are not the WiFi uplink. */
export const managedSta = (wifi: WiFiSummary | undefined): Sta | undefined =>
  wifi?.stas.find((sta) => sta.uplink);

/** STAs made outside Travo (LuCI): listed, never changed. */
export const foreignStas = (wifi: WiFiSummary | undefined): Sta[] =>
  wifi?.stas.filter((sta) => !sta.uplink) ?? [];

function status(uplink: Uplink, input: RowInput): RowStatus | undefined {
  const { state, failover } = input;
  const tracked =
    failover?.running && failover.uplinks.includes(uplink)
      ? failover.states.find((it) => it.name === uplink)
      : undefined;
  const up = state === 'active' || state === 'standby';
  // Failover tests a real connection, so it knows more than "has an address".
  if (up && tracked && !tracked.up) return { kind: 'warn', text: m.uplink_row_no_internet() };
  if (state === 'unknown' && tracked) {
    return tracked.up
      ? { kind: 'ok', text: m.failover_up() }
      : { kind: 'neutral', text: m.failover_down() };
  }
  if (state === 'standby' && input.routeKnown === false) {
    return { kind: 'ok', text: m.failover_up() };
  }
  // An unplugged cable or phone is the normal case here, not a problem.
  if (state === 'down') return { kind: 'neutral', text: stateLabel.down() };
  return { kind: sourceKind[state], text: stateLabel[state]() };
}

const protoLabel: Record<string, () => string> = {
  dhcp: m.uplink_row_dhcp,
  static: m.wan_proto_static,
  pppoe: m.wan_proto_pppoe,
};

export function wanRow(input: RowInput): UplinkRow {
  const { live, stale } = input;
  const proto = live?.proto ? (protoLabel[live.proto]?.() ?? live.proto) : undefined;
  return {
    label: m.uplink_priority_wan(),
    description: facts([live?.ipv4, proto], stale),
    status: status('wan', input),
  };
}

export function wifiRow(
  input: RowInput & { wifi?: WiFiSummary; mac?: MACPolicy | null; busy?: boolean },
): UplinkRow {
  const label = m.uplink_priority_wwan();
  if (input.wifi === undefined) return { label, status: status('wwan', input) };
  const sta = managedSta(input.wifi);
  if (!sta) return { label, description: m.wifi_no_uplink(), action: 'connect' };

  // The stream can still hold the network the router just left.
  const live = input.live?.ssid === sta.ssid ? input.live : undefined;
  const row: UplinkRow = {
    label: `${label} · ${sta.ssid}`,
    description: input.busy
      ? m.wifi_disconnect_busy()
      : join([
          facts(
            [
              live?.ipv4,
              live?.band ? bandLabel(live.band) : undefined,
              live?.signal_dbm == null ? undefined : signalLabel(live.signal_dbm),
            ],
            input.stale,
          ),
          input.mac &&
            input.mac.mode !== 'default' &&
            m.uplink_row_mac({ mode: macModeLabel[input.mac.mode]() }),
        ]),
    action: 'disconnect',
  };
  if (sta.associated === false) {
    row.status = { kind: 'warn', text: m.wifi_not_connected() };
  } else if (sta.associated === null) {
    row.status = { kind: 'neutral', text: m.wifi_unknown() };
  } else if (live && input.state === 'down') {
    row.status = { kind: 'warn', text: m.uplink_row_no_address() };
  } else if (!live || input.state === 'unknown' || input.state === 'not_configured') {
    row.status = { kind: 'ok', text: m.wifi_connected() };
  } else {
    row.status = status('wwan', input);
  }
  return row;
}

export function usbRow(input: RowInput & { usb?: USBTetherStatus }): UplinkRow {
  const { usb } = input;
  const label = m.uplink_priority_usb();
  if (!usb) return { label, status: status('usbtether', input) };

  if (usb.configured) {
    const missing = boundLinkMissing(usb);
    const link = usb.links.find((it) => it.name === usb.device);
    return {
      label: link ? `${label} · ${phoneLabel(link.kind)}` : label,
      description: missing
        ? m.usbtether_bound_missing({ device: usb.device })
        : facts([usb.ipv4 || input.live?.ipv4, usb.device], input.stale),
      status: missing
        ? { kind: 'warn', text: m.uplink_row_phone_missing() }
        : status('usbtether', {
            ...input,
            state: usb.up ? (input.state === 'active' ? 'active' : 'standby') : 'down',
          }),
      action: 'stop',
    };
  }

  const [first, ...more] = usb.links;
  if (usb.install_blocked) {
    return {
      label,
      status: { kind: 'warn', text: m.usbtether_install_blocked() },
      action: 'setup',
    };
  }
  if (!first) {
    const ready =
      driverState(usb, 'android') === 'installed' || driverState(usb, 'ios') === 'installed';
    return ready
      ? { label, description: m.uplink_row_plug_in() }
      : { label, description: m.uplink_row_usb_new(), action: 'setup' };
  }
  if (more.length > 0) {
    return {
      label,
      description: m.uplink_row_phones({ count: usb.links.length }),
      action: 'choose',
    };
  }
  return {
    label: `${label} · ${phoneLabel(first.kind)}`,
    description:
      first.kind === 'ipheth' && first.carrier === false
        ? m.usbtether_iphone_hint()
        : m.uplink_row_phone_ready(),
    action: 'use',
  };
}
