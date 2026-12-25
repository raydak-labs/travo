import type {
  DashboardConnectivityInternet,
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
  /** The stream's last read failed: the list says so once, and no row claims a colour. */
  stale?: boolean;
  /** Whether the default route is known; without it "standby" is only a guess. */
  routeKnown?: boolean;
  failover?: FailoverStatus;
  /** The daemon's check through the default route: it speaks for the active uplink only. */
  internet?: DashboardConnectivityInternet;
};

const join = (parts: (string | null | undefined | false)[]) =>
  parts.filter(Boolean).join(' · ') || undefined;

// A value keeps together when the line breaks: "-63 dBm", "5 GHz".
const facts = (known: (string | null | undefined)[]) =>
  join(known.map((it) => it?.replaceAll(' ', '\u00a0')));

/** The STA Travo manages, or undefined: STAs made elsewhere are not the WiFi uplink. */
export const managedSta = (wifi: WiFiSummary | undefined): Sta | undefined =>
  wifi?.stas.find((sta) => sta.uplink);

/** STAs made outside Travo (LuCI): listed, never changed. */
export const foreignStas = (wifi: WiFiSummary | undefined): Sta[] =>
  wifi?.stas.filter((sta) => !sta.uplink) ?? [];

const outsideFailover = (uplink: Uplink, failover: FailoverStatus | undefined) =>
  failover?.running === true && failover.active && !failover.uplinks.includes(uplink);

/** Why an uplink with an address still brings no internet, when something tested it. */
function noInternet(uplink: Uplink, { state, failover, internet }: RowInput): string | undefined {
  const online = failover?.states.find((it) => it.name === uplink)?.online;
  // Login pages often let pings through. When the pings here fail, failover sends the check through
  // another uplink that answers, so the login page belongs to this one only if none does.
  const elsewhere = online === false && failover?.states.some((it) => it.online);
  if (state === 'active' && internet === 'captive' && !elsewhere) return m.uplink_row_login();
  if (online === false) return m.uplink_row_no_internet();
  // While failover runs the check can leave through another uplink than the default route's.
  if (online === true || failover?.running || state !== 'active') return undefined;
  return internet === 'offline' ? m.uplink_row_no_internet() : undefined;
}

function status(uplink: Uplink, input: RowInput): RowStatus {
  const { state, failover } = input;
  const known = (kind: StatusKind, text: string): RowStatus => ({
    kind: input.stale ? 'neutral' : kind,
    text,
  });
  // Failover reads netifd too, so it answers while the stream has nothing.
  if (state === 'unknown') {
    const up = failover?.running && failover.states.find((it) => it.name === uplink)?.up;
    const problem = up && noInternet(uplink, input);
    if (problem) return known('warn', problem);
    return up ? known('ok', m.failover_up()) : { kind: 'neutral', text: stateLabel.unknown() };
  }
  const problem = state === 'down' ? undefined : noInternet(uplink, input);
  if (problem) return known('warn', problem);
  if (state === 'standby') {
    // Failover never moves traffic to an uplink it does not use: "Standby" would promise that.
    if (outsideFailover(uplink, failover)) {
      return { kind: 'neutral', text: m.uplink_row_not_in_failover() };
    }
    if (input.routeKnown === false) return known('ok', m.failover_up());
  }
  // An unplugged cable or phone is the normal case here, not a problem.
  return known(sourceKind[state], stateLabel[state]());
}

const protoLabel: Record<string, () => string> = {
  dhcp: m.uplink_row_dhcp,
  static: m.wan_proto_static,
  pppoe: m.wan_proto_pppoe,
};

export function wanRow(input: RowInput): UplinkRow {
  const { live } = input;
  const proto = live?.proto ? (protoLabel[live.proto]?.() ?? live.proto) : undefined;
  return {
    label: m.uplink_priority_wan(),
    description: facts([live?.ipv4, proto]),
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
          facts([
            live?.ipv4,
            live?.band ? bandLabel(live.band) : undefined,
            live?.signal_dbm == null ? undefined : signalLabel(live.signal_dbm),
          ]),
          input.mac &&
            input.mac.mode !== 'default' &&
            m.uplink_row_mac({ mode: macModeLabel[input.mac.mode]() }),
        ]),
    action: 'disconnect',
  };
  // The stream is newer than the WiFi status, which is read once and after each change.
  if (live && (input.state === 'active' || input.state === 'standby')) {
    row.status = status('wwan', input);
  } else if (sta.associated === false) {
    row.status = { kind: 'warn', text: m.wifi_not_connected() };
  } else if (sta.associated === null) {
    row.status = { kind: 'neutral', text: m.wifi_unknown() };
  } else if (live && input.state === 'down') {
    row.status = { kind: input.stale ? 'neutral' : 'warn', text: m.uplink_row_no_address() };
  } else {
    row.status = { kind: 'ok', text: m.wifi_connected() };
  }
  return row;
}

/** The phone's own status is newer than the stream; only the stream knows the route. */
function usedPhone(input: RowInput, up: boolean): RowStatus {
  if (!up) return { kind: 'neutral', text: stateLabel.down() };
  if (input.state === 'active') return status('usbtether', input);
  if (input.state === 'standby' || outsideFailover('usbtether', input.failover)) {
    return status('usbtether', { ...input, state: 'standby' });
  }
  const problem = noInternet('usbtether', input);
  if (problem) return { kind: input.stale ? 'neutral' : 'warn', text: problem };
  return { kind: input.stale ? 'neutral' : 'ok', text: m.failover_up() };
}

export function usbRow(input: RowInput & { usb?: USBTetherStatus; busy?: boolean }): UplinkRow {
  const row = phoneRow(input);
  return input.busy ? { ...row, description: m.uplink_row_usb_busy() } : row;
}

function phoneRow(input: RowInput & { usb?: USBTetherStatus }): UplinkRow {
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
        : join([
            facts([usb.ipv4 || input.live?.ipv4, usb.device]),
            usb.install_blocked && m.usbtether_install_blocked(),
          ]),
      status: missing
        ? { kind: 'warn', text: m.uplink_row_phone_missing() }
        : usedPhone(input, usb.up),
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
