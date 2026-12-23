import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetWiFiUplinkMacQueryKey } from '../api/gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import WiFiUplinkMAC from './WiFiUplinkMAC.svelte';

const page = () => render(WiFiUplinkMAC, { props: { apply: () => {} } }).body;

describe('WiFi uplink MAC', () => {
  beforeEach(resetQueries);

  it('asks for an uplink when there is none', () => {
    seedQuery(getGetWiFiUplinkMacQueryKey(), null);
    expect(page()).toContain('Join an uplink first.');
  });

  it('keeps "no uplink" as the last known value when a refresh fails', () => {
    seedQueryError(getGetWiFiUplinkMacQueryKey(), 'boom', null);
    const body = page();
    expect(body).toContain('Join an uplink first.');
    expect(body).toContain('Last known value');
  });

  it('marks the mode in force and asks for an address only for Custom', () => {
    const policy = { mode: 'random', macaddr: 'random', effective: '02:11:22:33:44:55' };
    seedQuery(getGetWiFiUplinkMacQueryKey(), policy);
    const body = page();
    const picked = body.split('data-state="on"')[1]?.split('</button>')[0];
    expect(picked).toContain('Random');
    expect(body).not.toContain('wifi-mac-custom');
    seedQuery(getGetWiFiUplinkMacQueryKey(), { ...policy, mode: 'custom' });
    expect(page()).toContain('wifi-mac-custom');
  });
});
