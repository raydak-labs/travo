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

// The Quick status section, cut at the next section so the hidden map does not interfere.
const quick = (body: string) => {
  const start = body.indexOf('Quick status');
  return body.slice(start, body.indexOf('aria-labelledby', start + 1));
};
const vpnSection = (body: string) => {
  const start = body.indexOf('>VPN</h2>');
  return body.slice(start, body.indexOf('aria-labelledby', start + 1));
};
const wwanCard = (body: string) => {
  const start = body.indexOf('WiFi uplink (wwan)</h3>');
  return body.slice(start, body.indexOf('</dl>', start));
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

  it('shows the internet state in Quick status, so phones see it without the map', () => {
    const part = quick(dashboard());
    expect(part).toContain('Internet');
    expect(part).toContain('Online');
    expect(part).not.toContain('Last known value');
  });

  it('leaves internet, clients and traffic to the map from lg', () => {
    const body = dashboard();
    expect(body).toMatch(
      /<div class="lg:hidden"><section[^>]*>(?:(?!<section).)*Quick status<\/h2>/s,
    );
    for (const label of ['Internet', 'Clients', 'Traffic']) expect(quick(body)).toContain(label);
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
    // Only the selection is known, not which profile the running tunnel uses.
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

  it('marks partial client counts as incomplete and keeps them', () => {
    dashboardEvents.clients.data = { ...clients, partial: true };
    const part = quick(dashboard());
    expect(part).toContain('1 on WiFi · 1 wired');
    expect(part).toContain('Incomplete');
  });

  it('keeps the last client counts dimmed and marked when the clients read fails', () => {
    const part = quick(dashboard({ clients: failed }));
    expect(part).toContain('1 on WiFi · 1 wired');
    expect(part).toContain('opacity-60');
    expect(part).toContain('Last known value');
  });

  it('dims only the uplink rate when throughput fails', () => {
    const card = wwanCard(dashboard({ throughput: failed }));
    expect(card).toContain('Active');
    expect(card).toMatch(/opacity-60" data-rate/);
    expect(card.slice(0, card.indexOf('<dl'))).not.toContain('Last known value');
  });

  it('marks the uplink state stale when connectivity fails, keeping it', () => {
    const card = wwanCard(dashboard({ connectivity: failed }));
    expect(card.slice(0, card.indexOf('<dl'))).toContain('Last known value');
    expect(card).toContain('Active');
  });
});
