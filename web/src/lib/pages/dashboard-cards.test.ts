import { render } from 'svelte/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  getGetVpnKillSwitchQueryKey,
  getGetVpnProfilesQueryKey,
  getGetVpnStatusQueryKey,
} from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { clients, connectivity, tailscale, throughput, uplinks } from '../topology.test-inputs';
import type { LoadStatus } from '../ui/load-status';
import { switchState } from '../ui/switch-html.test-helper';
import Dashboard from './Dashboard.svelte';

// Responses of the mock daemon (topology.test-inputs); only the load states change per test.
const { dashboardEvents } = vi.hoisted(() => {
  const source = () => ({
    status: { state: 'ready' } as LoadStatus,
    data: undefined as unknown,
    retry: () => {},
  });
  return {
    dashboardEvents: {
      connectivity: source(),
      resources: source(),
      throughput: source(),
      tailscale: source(),
      uplinks: source(),
      clients: source(),
      alerts: source(),
    },
  };
});
vi.mock('../dashboard-events.svelte', () => ({ dashboardEvents }));

const failed: LoadStatus = { state: 'error', message: 'Source unavailable' };

function dashboard(patch: Partial<Record<keyof typeof dashboardEvents, LoadStatus>> = {}) {
  for (const key of Object.keys(dashboardEvents) as (keyof typeof dashboardEvents)[]) {
    dashboardEvents[key].status = patch[key] ?? { state: 'ready' };
  }
  return render(Dashboard, { props: { events: dashboardEvents as never } }).body.replace(
    /<!--.*?-->/g,
    '',
  );
}

const mapPart = (body: string, part: string) => {
  const start = body.indexOf(`data-part="${part}"`);
  return body.slice(start, body.indexOf('data-part=', start + 1));
};
const vpnSection = (body: string) => {
  const start = body.indexOf('>VPN</h2>');
  return body.slice(start, body.indexOf('aria-labelledby', start + 1));
};
describe('Dashboard cards', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
    vi.stubGlobal('document', { documentElement: { getAttribute: () => null } });
    dashboardEvents.connectivity.data = connectivity;
    dashboardEvents.throughput.data = throughput;
    dashboardEvents.uplinks.data = uplinks;
    dashboardEvents.clients.data = clients;
    dashboardEvents.tailscale.data = undefined;
  });
  afterEach(() => vi.unstubAllGlobals());

  it('shows internet, clients and traffic once, in the map', () => {
    const body = dashboard();
    expect(mapPart(body, 'router-badges')).toContain('<span class="sr-only">: Online</span>');
    expect(mapPart(body, 'sources').match(/data-rate/g)).toHaveLength(1);
    expect(body.match(/>1 on WiFi</g)).toHaveLength(1);
  });

  it('warns when nothing stops a leak', () => {
    const connected = {
      state: 'connected',
      stale: false,
      observed_at: '',
      handshake_age_seconds: 4,
    };
    seedQuery(getGetVpnStatusQueryKey(), connected);
    seedQuery(getGetVpnProfilesQueryKey(), {
      selected_id: 'a',
      profiles: [{ id: 'a', name: 'Mullvad DE' }],
    });
    seedQuery(getGetVpnKillSwitchQueryKey(), { enabled: false });
    // Not recorded which profile runs: the selected one may be another.
    expect(vpnSection(dashboard())).toContain('Connected');
    expect(vpnSection(dashboard())).not.toContain('Mullvad DE');
    expect(vpnSection(dashboard())).toContain('Kill switch off');
    seedQuery(getGetVpnKillSwitchQueryKey(), { enabled: true });
    expect(vpnSection(dashboard())).not.toContain('Kill switch off');
  });

  it('carries the Tailscale switch in the VPN section once installed', () => {
    dashboardEvents.tailscale.data = {
      ...tailscale,
      installed: true,
      running: true,
      backend_state: 'Running',
    };
    const part = vpnSection(dashboard());
    expect(part).toContain('href="#/vpn/tailscale"');
    expect(switchState(part, 'dashboard-tailscale-switch')).toEqual({
      checked: true,
      disabled: false,
    });
  });

  it('dims only the uplink rate when throughput fails', () => {
    const part = mapPart(dashboard({ throughput: failed }), 'sources');
    expect(part).toContain('Active');
    expect(part).toMatch(/opacity-60" data-rate/);
    expect(part).not.toContain('Last known value');
  });

  it('marks the uplink state stale when connectivity fails, keeping it', () => {
    const body = dashboard({ connectivity: failed });
    expect(mapPart(body, 'marks')).toContain('Last known value');
    expect(mapPart(body, 'sources')).toContain('Active');
  });
});
