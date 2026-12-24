import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { APConfig, WiFiSummary } from '../api/gen';
import { getGetWiFiAccessPointsQueryKey, getGetWiFiGuestQueryKey } from '../api/gen';
import type { QueryView } from '../query';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import WiFiAccessPoints from './WiFiAccessPoints.svelte';

const ap: APConfig = {
  band: '5g',
  enabled: true,
  guest: false,
  radio: 'radio0',
  section: 'default_radio0',
  security: 'protected',
  ssid: 'TravelAP',
};
const liveAP = (section: string, up: boolean | null) => ({
  ifname: 'phy0-ap0',
  radio: 'radio0',
  section,
  ssid: 'TravelAP',
  up,
});
const radio = (up: boolean) => [{ band: '5g' as const, disabled: false, name: 'radio0', up }];

const loaded = (data: WiFiSummary): QueryView<WiFiSummary> => ({
  data,
  error: null,
  isPending: false,
  isError: false,
  isFetching: false,
  refetch: () => {},
});

function page(live: Partial<WiFiSummary>, enabled = true) {
  seedQuery(getGetWiFiAccessPointsQueryKey(), [{ ...ap, enabled }]);
  return render(WiFiAccessPoints, {
    props: {
      live: loaded({ aps: [], radios: radio(true), stas: [], ...live }),
      apply: async () => true,
    },
  }).body;
}

describe('WiFi access points', () => {
  beforeEach(resetQueries);

  it('marks an enabled AP that is down, also when its radio lists no interface', () => {
    expect(page({ aps: [liveAP('default_radio0', false)] })).toContain('status-danger');
    expect(page({ radios: radio(false) })).toContain('status-danger');
    expect(page({ aps: [liveAP('default_radio0', true)] })).not.toContain('status-danger');
    expect(page({ radios: radio(false) }, false), 'a switched-off AP').not.toContain(
      'status-danger',
    );
  });

  it('says Unknown, not Down, when the state could not be read', () => {
    const body = page({ aps: [liveAP('default_radio0', null)] });
    expect(body).toContain('Unknown');
    expect(body).not.toContain('status-danger');
  });

  it('reports one failure with one Retry when every WiFi read fails', () => {
    seedQueryError(getGetWiFiAccessPointsQueryKey(), 'WiFi is unavailable');
    seedQueryError(getGetWiFiGuestQueryKey(), 'WiFi is unavailable');
    const live = { ...loaded({ aps: [], radios: [], stas: [] }), data: undefined, isError: true };
    const body = render(WiFiAccessPoints, { props: { live, apply: async () => true } }).body;
    expect(body.match(/role="alert"/g)).toHaveLength(1);
    expect(body).not.toContain('Guest network');
  });

  it('marks an enabled guest network that is down', () => {
    seedQuery(getGetWiFiGuestQueryKey(), {
      configured: true,
      enabled: true,
      ssid: 'Guests',
      subnet: '192.168.2.0/24',
    });
    const aps = [liveAP('default_radio0', true), liveAP('guest', false)];
    expect(page({ aps })).toContain('status-danger');
  });
});
