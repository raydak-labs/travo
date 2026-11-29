import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import type { Sta } from '../api/gen';
import WiFiUplinkStatus from './WiFiUplinkStatus.svelte';

// The mock device's connected uplink STA (wifi-summary.test.ts uses the same shape).
const sta: Sta = {
  section: 'wwan',
  radio: 'radio0',
  ssid: 'HomeUplink',
  ifname: 'phy0-sta0',
  uplink: true,
  associated: true,
};

function row(busy: boolean): string {
  return render(WiFiUplinkStatus, { props: { stas: [sta], busy, disconnect: () => {} } }).body;
}

describe('WiFi uplink status', () => {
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
});
