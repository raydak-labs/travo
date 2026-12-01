import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getWiFiUplinkMacQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import WiFiUplinkMAC from './WiFiUplinkMAC.svelte';

const page = () => render(WiFiUplinkMAC, { props: { apply: () => {} } }).body;

describe('WiFi uplink MAC', () => {
  beforeEach(resetQueries);

  it('asks for an uplink when there is none', () => {
    seedQuery(getWiFiUplinkMacQueryKey(), null);
    expect(page()).toContain('Join an uplink first.');
  });

  it('keeps "no uplink" as the last known value when a refresh fails', () => {
    seedQueryError(getWiFiUplinkMacQueryKey(), 'boom', null);
    const body = page();
    expect(body).toContain('Join an uplink first.');
    expect(body).toContain('Last known value');
  });
});
