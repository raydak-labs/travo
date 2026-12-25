import { describe, expect, it } from 'vitest';
import type {
  DashboardUplink,
  FailoverStatus,
  MACPolicy,
  Sta,
  USBTetherStatus,
  WiFiSummary,
} from './api/gen';
import { foreignStas, usbRow, wanRow, wifiRow } from './uplink-rows';

// The mock device's connected uplink STA (wifi-summary.test.ts uses the same shape).
const sta: Sta = {
  section: 'wwan',
  radio: 'radio0',
  ssid: 'HomeUplink',
  security: 'wpa2',
  ifname: 'phy0-sta0',
  uplink: true,
  associated: true,
};
// A STA made outside Travo (e.g. in LuCI), not bound to wwan: Disconnect never disables it.
const foreign: Sta = { ...sta, section: 'foreign', ssid: 'OtherUplink', uplink: false };
const summary = (...stas: Sta[]): WiFiSummary => ({ radios: [], stas, aps: [] });

const live = {
  name: 'wwan',
  ssid: 'HomeUplink',
  ipv4: '192.168.90.241/24',
  band: '5g',
  signal_dbm: -63,
} as DashboardUplink;

const failover = (up: boolean, online: boolean | null = up): FailoverStatus => ({
  enabled: true,
  uplinks: ['wan', 'wwan'],
  installed: true,
  running: true,
  active: true,
  blocked: false,
  states: [
    { name: 'wan', up, online },
    { name: 'wwan', up, online },
    { name: 'usbtether', up: false, online: null },
  ],
  warnings: [],
});

describe('WAN row', () => {
  const wan = { name: 'wan', ipv4: '10.0.0.2/24', proto: 'dhcp' } as DashboardUplink;

  it('names address and protocol, and claims no colour when old', () => {
    expect(wanRow({ state: 'active', live: wan }).description).toBe('10.0.0.2/24 · DHCP');
    expect(wanRow({ state: 'active', live: wan, stale: true }).status).toEqual({
      kind: 'neutral',
      text: 'Active',
    });
  });

  it('keeps an unknown state unknown and an unplugged cable calm', () => {
    expect(wanRow({ state: 'unknown' }).status).toEqual({ kind: 'neutral', text: 'Unknown' });
    expect(wanRow({ state: 'down' }).status).toEqual({ kind: 'neutral', text: 'Down' });
  });

  it('promises Standby only for uplinks failover uses', () => {
    const on = failover(true);
    expect(wanRow({ state: 'standby', live: wan, failover: on }).status?.text).toBe('Standby');
    const without = { ...on, uplinks: ['wwan', 'usbtether'] } as FailoverStatus;
    expect(wanRow({ state: 'standby', live: wan, failover: without }).status).toEqual({
      kind: 'neutral',
      text: 'Not in failover',
    });
    const off = { ...without, running: false };
    expect(wanRow({ state: 'standby', live: wan, failover: off }).status?.text).toBe('Standby');
  });

  it('says No internet when failover pings through the uplink get no answer', () => {
    const problem = { kind: 'warn', text: 'No internet' };
    const lost = failover(true, false);
    for (const state of ['active', 'standby', 'unknown'] as const) {
      expect(wanRow({ state, live: wan, failover: lost }).status, state).toEqual(problem);
    }
    expect(wanRow({ state: 'down', failover: lost }).status?.text).toBe('Down');
    expect(wanRow({ state: 'active', live: wan, failover: lost, stale: true }).status?.kind).toBe(
      'neutral',
    );
  });

  it('asks for the login on a captive network, whatever the pings say', () => {
    const text = (state: 'active' | 'standby', online: boolean) =>
      wanRow({ state, live: wan, failover: failover(online), internet: 'captive' }).status?.text;
    expect(text('active', false)).toBe('Login needed');
    expect(text('active', true)).toBe('Login needed');
    expect(text('standby', false)).toBe('No internet');
    expect(text('standby', true)).toBe('Standby');
    const moved = failover(false);
    moved.states = [
      { name: 'wan', up: true, online: false },
      { name: 'wwan', up: true, online: true },
    ];
    const row = wanRow({ state: 'active', live: wan, failover: moved, internet: 'captive' });
    expect(row.status?.text, 'the check left through WiFi').toBe('No internet');
  });

  it("uses the daemon's own check for the active uplink while failover is off", () => {
    const off = { ...failover(true, null), running: false };
    const text = (input: Partial<Parameters<typeof wanRow>[0]>) =>
      wanRow({ state: 'active', live: wan, failover: off, ...input }).status?.text;
    expect(text({ internet: 'offline' })).toBe('No internet');
    expect(text({ internet: 'captive' })).toBe('Login needed');
    expect(text({ internet: 'online' })).toBe('Active');
    expect(text({ internet: 'unknown' })).toBe('Active');
    expect(text({ internet: 'offline', state: 'standby' }), 'not tested').toBe('Standby');
    expect(text({ internet: 'offline', failover: failover(true) }), 'pings answered').toBe(
      'Active',
    );
  });

  it('does not call an uplink standby while the route is not known', () => {
    expect(wanRow({ state: 'standby', live: wan, routeKnown: false }).status?.text).toBe('Up');
  });
});

describe('WiFi row', () => {
  it('names the network, its facts and Disconnect', () => {
    const row = wifiRow({ state: 'active', live, wifi: summary(foreign, sta) });
    expect(row).toEqual({
      label: 'WiFi · HomeUplink',
      description: '192.168.90.241/24 · 5\u00a0GHz · -63\u00a0dBm',
      status: { kind: 'ok', text: 'Active' },
      action: 'disconnect',
    });
  });

  it('shows the facts only of the network it names', () => {
    const old = { ...live, ssid: 'PreviousNetwork' };
    const row = wifiRow({ state: 'active', live: old, wifi: summary(sta) });
    expect(row.description).toBeUndefined();
    expect(row.status?.text).toBe('Connected');
  });

  it('offers Connect without an uplink, and never Disconnect for a STA made elsewhere', () => {
    expect(wifiRow({ state: 'not_configured', wifi: summary(foreign) })).toMatchObject({
      description: 'No uplink configured',
      action: 'connect',
    });
    expect(foreignStas(summary(foreign, sta))).toEqual([foreign]);
  });

  it('never reads a failed WiFi status as no uplink', () => {
    const row = wifiRow({ state: 'active', live });
    expect(row.action).toBeUndefined();
    expect(row.description).toBeUndefined();
  });

  it('flags a lost link and a link without an address', () => {
    const lost = summary({ ...sta, associated: false });
    expect(wifiRow({ state: 'down', live, wifi: lost }).status?.text).toBe('Not connected');
    const back = wifiRow({ state: 'active', live, wifi: lost });
    expect(back.status?.text, 'the stream is newer than the WiFi status').toBe('Active');
    const noAddress = wifiRow({ state: 'down', live: { ...live, ipv4: '' }, wifi: summary(sta) });
    expect(noAddress.status).toEqual({ kind: 'warn', text: 'No address' });
  });

  it('hints at a MAC address that is not the factory one, and says why it waits', () => {
    const mac = { mode: 'random', effective: null } as MACPolicy;
    const input = { state: 'active', live, wifi: summary(sta) } as const;
    expect(wifiRow({ ...input, mac }).description).toContain('Random MAC');
    expect(wifiRow({ ...input, mac: { ...mac, mode: 'default' } }).description).not.toContain(
      'MAC',
    );
    expect(wifiRow({ ...input, busy: true }).description).toBe(
      'Wait for the current WiFi change to finish.',
    );
  });
});

describe('USB row', () => {
  const base: USBTetherStatus = {
    links: [],
    drivers: [{ package: 'kmod-usb-net-rndis', phone: 'android', state: 'absent' }],
    configured: false,
    device: '',
    in_wan_zone: false,
    up: false,
    ipv4: '',
    install_blocked: false,
  };
  const phone = { name: 'usb0', kind: 'rndis', carrier: true } as const;
  const row = (over: Partial<USBTetherStatus>, state: 'active' | 'down' = 'down') =>
    usbRow({ state, usb: { ...base, ...over } });

  it('leads from the drivers to the phone to using it', () => {
    expect(row({}).action).toBe('setup');
    const drivers: USBTetherStatus['drivers'] = [
      { package: 'kmod-usb-net-rndis', phone: 'android', state: 'installed' },
    ];
    expect(row({ drivers })).toEqual({
      label: 'USB tethering',
      description: 'Connect a phone by USB and turn on tethering.',
    });
    expect(row({ links: [phone] })).toMatchObject({
      label: 'USB tethering · Android',
      action: 'use',
    });
    expect(row({ links: [phone, { ...phone, name: 'usb1' }] })).toMatchObject({
      description: '2 phones connected',
      action: 'choose',
    });
  });

  it('shows the phone in use with a way to stop, plugged in or not', () => {
    const used = { configured: true, device: 'usb0', up: true, ipv4: '192.168.42.5/24' };
    expect(row({ ...used, links: [phone] }, 'active')).toEqual({
      label: 'USB tethering · Android',
      description: '192.168.42.5/24 · usb0',
      status: { kind: 'ok', text: 'Active' },
      action: 'stop',
    });
    expect(row({ ...used, up: false })).toMatchObject({
      status: { kind: 'warn', text: 'Phone missing' },
      action: 'stop',
    });
  });

  it('keeps to what is known: the route, a running change, an unfinished install', () => {
    const used = { ...base, links: [phone], configured: true, device: 'usb0', up: true };
    expect(usbRow({ state: 'unknown', usb: used }).status?.text).toBe('Up');
    expect(usbRow({ state: 'unknown', usb: used, failover: failover(true) }).status?.text).toBe(
      'Not in failover',
    );
    expect(usbRow({ state: 'active', usb: used, busy: true }).description).toContain('Wait');
    expect(row({ ...used, install_blocked: true }).description).toContain(
      'Driver install unfinished',
    );
  });

  it('tells how to unlock an iPhone and flags an unfinished driver install', () => {
    const iphone = { name: 'eth1', kind: 'ipheth', carrier: false } as const;
    expect(row({ links: [iphone] }).description).toContain('tap Trust');
    expect(row({ install_blocked: true })).toMatchObject({
      status: { kind: 'warn', text: 'Driver install unfinished' },
      action: 'setup',
    });
  });
});
