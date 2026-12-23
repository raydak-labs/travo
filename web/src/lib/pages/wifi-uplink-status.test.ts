import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import type { DashboardUplink, Sta } from '../api/gen';
import WiFiUplinkStatus from './WiFiUplinkStatus.svelte';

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
const foreign: Sta = {
  ...sta,
  section: 'foreign',
  ssid: 'OtherUplink',
  ifname: 'phy0-sta1',
  uplink: false,
};

function rows(stas: Sta[], busy = false): string {
  return render(WiFiUplinkStatus, { props: { stas, busy, disconnect: () => {} } }).body;
}

function row(busy: boolean): string {
  return rows([sta], busy);
}

function disconnectButtons(body: string): number {
  return (body.replace(/<!--[^>]*-->/g, '').match(/<button[^>]*>\s*Disconnect\s*<\/button>/g) ?? [])
    .length;
}

// The markup of the settings row labelled ssid.
function rowOf(body: string, ssid: string): string {
  const row = body.split('data-slot="settings-row"').find((part) => part.includes(ssid));
  if (row === undefined) throw new Error(`no row for ${ssid}`);
  return row;
}

describe('WiFi uplink status', () => {
  it('offers Disconnect on the managed uplink', () => {
    const body = rows([sta]);
    expect(body).toContain('HomeUplink');
    expect(disconnectButtons(body)).toBe(1);
  });

  it('lists a foreign STA beside the uplink without its own Disconnect', () => {
    const body = rows([foreign, sta]);
    expect(rowOf(body, 'OtherUplink')).toContain('Connected');
    expect(disconnectButtons(rowOf(body, 'OtherUplink'))).toBe(0);
    expect(rowOf(body, 'HomeUplink')).toContain('Connected');
    expect(disconnectButtons(rowOf(body, 'HomeUplink'))).toBe(1);
  });

  it('offers no Disconnect when only a foreign STA is active', () => {
    const body = rows([foreign]);
    expect(body).toContain('OtherUplink');
    expect(body).toContain('Connected');
    expect(disconnectButtons(body)).toBe(0);
  });

  it('says why Disconnect is disabled while a WiFi change runs', () => {
    const body = row(true);
    expect(body.replace(/<!--[^>]*-->/g, '')).toMatch(
      /<button[^>]*\sdisabled[\s=>][^>]*>\s*Disconnect\s*<\/button>/,
    );
    expect(body).toContain('Wait for the current WiFi change to finish.');
  });

  it('gives no reason while Disconnect is available', () => {
    expect(row(false)).not.toContain('Wait for the current WiFi change to finish.');
  });

  it('shows address and signal only of the network it names, and marks them when old', () => {
    const live = {
      name: 'wwan',
      ssid: 'HomeUplink',
      ipv4: '192.168.90.241/24',
      band: '5g',
      signal_dbm: -63,
    } as DashboardUplink;
    const facts = (over: Partial<DashboardUplink>, liveStale = false) =>
      render(WiFiUplinkStatus, {
        props: {
          stas: [sta],
          busy: false,
          disconnect: () => {},
          live: { ...live, ...over },
          liveStale,
        },
      }).body;
    expect(facts({})).toContain('192.168.90.241/24 · 5 GHz · -63 dBm');
    expect(facts({})).not.toContain('Last known value');
    expect(facts({}, true)).toContain('Last known value');
    expect(facts({ ssid: 'PreviousNetwork' })).not.toContain('192.168.90.241');
  });
});
