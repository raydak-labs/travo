import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ApConfig } from '../api/gen';
import { getWiFiAccessPointsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import WiFiSetupCard from './WiFiSetupCard.svelte';

// The factory APs of testdata/device/axt1800-25.12.6/factory-default/uci-show-wireless.txt.
const factory: ApConfig[] = [
  {
    section: 'default_radio0',
    radio: 'radio0',
    band: '5g',
    ssid: 'OpenWrt',
    enabled: false,
    guest: false,
    security: 'open',
  },
  {
    section: 'default_radio1',
    radio: 'radio1',
    band: '2g',
    ssid: 'OpenWrt',
    enabled: false,
    guest: false,
    security: 'open',
  },
];

describe('wifi setup card', () => {
  beforeEach(resetQueries);

  it('asks for a name and key while the WiFi is as OpenWrt ships it', () => {
    seedQuery(getWiFiAccessPointsQueryKey(), factory);
    const body = render(WiFiSetupCard, { props: { apply: vi.fn() } }).body;
    expect(body).toContain('Set up WiFi');
    expect(body).toContain('value="Travo"');
    expect(body).toContain('minlength="8"');
    expect(body).toContain('Turn on WiFi');
  });

  it('stays away once an AP is on or has a key', () => {
    seedQuery(getWiFiAccessPointsQueryKey(), [{ ...factory[0], enabled: true }, factory[1]]);
    expect(render(WiFiSetupCard, { props: { apply: vi.fn() } }).body).not.toContain('Set up WiFi');
    seedQuery(getWiFiAccessPointsQueryKey(), [{ ...factory[0], security: 'protected' }]);
    expect(render(WiFiSetupCard, { props: { apply: vi.fn() } }).body).not.toContain('Set up WiFi');
  });

  it('offers a retry when the access points cannot be read', () => {
    seedQueryError(getWiFiAccessPointsQueryKey(), 'WiFi is unavailable');
    const body = render(WiFiSetupCard, { props: { apply: vi.fn() } }).body;
    expect(body).toContain('WiFi is unavailable');
    expect(body).toContain('Retry');
  });
});
