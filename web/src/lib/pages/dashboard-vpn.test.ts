import { render } from 'svelte/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TunnelStatus } from '../api/gen';
import {
  getGetVpnKillSwitchQueryKey,
  getGetVpnProfilesQueryKey,
  getGetVpnStatusQueryKey,
} from '../api/gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import type { LoadStatus } from '../ui/load-status';
import { switchState } from '../ui/switch-html.test-helper';
import Dashboard from './Dashboard.svelte';

const { dashboardEvents } = vi.hoisted(() => {
  const idle = () => ({ status: { state: 'ready' }, data: undefined, retry: () => {} });
  return {
    dashboardEvents: {
      connectivity: idle(),
      resources: idle(),
      throughput: idle(),
      tailscale: idle(),
      uplinks: idle(),
      clients: idle(),
      alerts: idle(),
    },
  };
});

function dashboard(
  state: TunnelStatus['state'] | undefined,
  status: LoadStatus = { state: 'ready' },
) {
  const snapshot =
    state &&
    ({
      state,
      stale: false,
      observed_at: '2026-11-13T22:47:16Z',
      handshake_age_seconds: null,
      profile_id: null,
      rx_bytes: null,
      tx_bytes: null,
      uptime_seconds: null,
    } satisfies TunnelStatus);
  if (status.state === 'error') seedQueryError(getGetVpnStatusQueryKey(), status.message, snapshot);
  else seedQuery(getGetVpnStatusQueryKey(), snapshot);
  return render(Dashboard, { props: { events: dashboardEvents as never } }).body.replace(
    /<!--.*?-->/g,
    '',
  );
}

describe('Dashboard VPN quick action', () => {
  beforeEach(() => {
    vi.stubGlobal('document', { documentElement: { getAttribute: () => null } });
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
  });
  afterEach(() => vi.unstubAllGlobals());

  it('can switch the tunnel on when a profile is ready', () => {
    const body = dashboard('configured');
    expect(switchState(body, 'dashboard-vpn-switch')).toEqual({ checked: false, disabled: false });
  });

  it('cannot switch on without a selected profile, says why and links to VPN', () => {
    const body = dashboard('disabled');
    expect(switchState(body, 'dashboard-vpn-switch')).toEqual({ checked: false, disabled: true });
    expect(body).toContain('No profile yet');
    expect(body).toContain('href="#/vpn"');
  });

  it('says that a saved profile still has to be selected', () => {
    seedQuery(getGetVpnProfilesQueryKey(), {
      profiles: [{ id: 'p1', name: 'Home' }],
      selected_id: null,
    });
    expect(dashboard('disabled')).toContain('No profile selected');
  });

  it.each(['enabled_not_up', 'no_handshake', 'connected'] as const)(
    'can switch the tunnel off when %s',
    (state) => {
      expect(switchState(dashboard(state), 'dashboard-vpn-switch')).toEqual({
        checked: true,
        disabled: false,
      });
    },
  );

  it.each([
    ['configured', true, 'LAN devices have no internet'],
    ['no_handshake', true, 'LAN devices have no internet'],
    ['connected', false, 'Kill switch off'],
    ['connected', true, undefined],
    ['configured', false, undefined],
  ] as const)('tunnel %s with the kill switch on: %s says %s', (state, enabled, hint) => {
    seedQuery(getGetVpnKillSwitchQueryKey(), { enabled });
    const shown = dashboard(state).match(/LAN devices have no internet|Kill switch off/)?.[0];
    expect(shown).toBe(hint);
  });

  it('offers to turn the VPN on only when a profile is ready', () => {
    seedQuery(getGetVpnKillSwitchQueryKey(), { enabled: true });
    expect(dashboard('configured')).toContain('Turn on VPN');
    const connecting = dashboard('no_handshake');
    expect(connecting).not.toContain('Turn on VPN');
    expect(connecting).toContain('Open VPN settings');
  });

  it('shows unavailable status without a toggle', () => {
    const body = dashboard(undefined, { state: 'error', message: 'Tunnel status unavailable' });
    expect(body).toContain('Tunnel status unavailable');
    expect(switchState(body, 'dashboard-vpn-switch')).toBeNull();
  });
});
