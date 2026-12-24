import { render } from 'svelte/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DashboardConnectivity } from '../api/gen';
import { resetQueries } from '../query.test-helper';
import type { LoadStatus } from '../ui/load-status';
import Dashboard from './Dashboard.svelte';

const { dashboardEvents } = vi.hoisted(() => ({
  dashboardEvents: {
    connectivity: { status: { state: 'ready' }, data: undefined as unknown, retry: vi.fn() },
    resources: { status: { state: 'ready' }, data: undefined, retry: vi.fn() },
    throughput: { status: { state: 'ready' }, data: undefined, retry: vi.fn() },
    tailscale: { status: { state: 'ready' }, data: undefined as unknown, retry: vi.fn() },
    uplinks: { status: { state: 'ready' }, data: undefined, retry: vi.fn() },
    clients: { status: { state: 'ready' }, data: undefined, retry: vi.fn() },
    alerts: { status: { state: 'ready' }, data: undefined, retry: vi.fn() },
  },
}));
vi.mock('../dashboard-events.svelte', () => ({ dashboardEvents }));

type Snapshot = Omit<DashboardConnectivity, 'captive' | 'medium'> & {
  medium?: DashboardConnectivity['medium'];
  captive?: Partial<DashboardConnectivity['captive']>;
};

function dashboard(status: LoadStatus, data: Snapshot | undefined) {
  dashboardEvents.connectivity.status = status;
  dashboardEvents.connectivity.data = data && {
    medium: null,
    ...data,
    captive: {
      dns_bypass: false,
      pending: false,
      restore_in_seconds: null,
      dhcp_renew: 'not_applicable',
      ...data.captive,
    },
  };
  return render(Dashboard, { props: { events: dashboardEvents as never } }).body;
}

describe('Dashboard connectivity', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
    vi.stubGlobal('document', { documentElement: { getAttribute: () => null } });
  });
  afterEach(() => vi.unstubAllGlobals());

  it('shows the internet state on the network map, without a separate connectivity card', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        medium: 'wifi',
        carrier: true,
        internet: 'offline',
        portal_url: null,
      },
    );
    expect(body).toContain('Network map');
    expect(body).toContain('Internet: No internet');
    expect(body).not.toContain('Active uplink');
    expect(body).not.toContain('Link up');
  });

  it('keeps the last connectivity on the map, dimmed and marked, when a refresh fails', () => {
    const body = dashboard(
      { state: 'error', message: 'Connectivity unavailable' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        medium: 'wifi',
        carrier: true,
        internet: 'captive',
        portal_url: null,
      },
    ).replace(/<!--.*?-->/g, '');
    const router = body.slice(
      body.indexOf('data-part="router"'),
      body.indexOf('data-part="clients"'),
    );
    expect(router).toContain('Captive portal');
    expect(body.slice(body.indexOf('data-part="marks"'))).toContain('Last known value');
    expect(router).toContain('opacity-60');
  });

  it('has no refresh button for the pushed connectivity source', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        carrier: true,
        internet: 'online',
        portal_url: null,
      },
    );
    expect(body).not.toContain('>Refresh<');
  });

  it('keeps the WiFi button available when connectivity is unavailable', () => {
    const body = dashboard({ state: 'error', message: 'Connectivity unavailable' }, undefined);

    expect(body).toContain('Connect to WiFi');
    expect(body.replace(/<!--.*?-->/g, '')).toMatch(
      /<a[^>]*href="#\/internet\?connect"[^>]*>[\s\S]*?Connect to WiFi<\/a>/,
    );
  });

  it('shows no hotel login card unless a portal is detected', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        medium: 'wifi',
        carrier: true,
        internet: 'online',
        portal_url: null,
      },
    );
    expect(body).not.toContain('Hotel WiFi login');
    expect(body).not.toContain('Open hotel login');
  });

  it('links the detected portal in a new tab', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        carrier: true,
        internet: 'captive',
        portal_url: 'http://portal.example/login?a=1&b=2',
      },
    ).replace(/<!--.*?-->/g, '');
    expect(body).toContain('Hotel WiFi login');
    const link = body.match(/<a[^>]*>Open hotel login<\/a>/)?.[0] ?? '';
    expect(link).toContain('href="http://portal.example/login?a=1&amp;b=2"');
    expect(link).toContain('target="_blank"');
    expect(link).toContain('rel="noopener noreferrer"');
  });

  it('offers the automatic login only while a portal is detected', () => {
    const snapshot = {
      active_interface: 'phy0-sta0',
      uplink_interface: 'phy0-sta0',
      carrier: true,
      internet: 'captive',
      portal_url: 'http://portal.example/login',
    } as const;
    expect(dashboard({ state: 'ready' }, snapshot)).toContain('Try automatic login');
    const offline = dashboard(
      { state: 'ready' },
      { ...snapshot, internet: 'offline', portal_url: null },
    );
    // Offline, a login page is only a guess: the card names the fact.
    expect(offline).not.toContain('Hotel WiFi login');
    expect(offline).not.toContain('Try automatic login');
  });

  it('offers the DNS bypass when connected but offline, and hides it when online', () => {
    const offline = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        medium: 'wifi',
        carrier: true,
        internet: 'offline',
        portal_url: null,
      },
    );
    expect(offline).toContain('If this network has a login page');
    expect(offline).toContain('Use hotel DNS for 5 min');
    expect(offline).not.toContain('Open hotel login');
    const noLink = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        medium: 'wifi',
        carrier: false,
        internet: 'offline',
        portal_url: null,
      },
    );
    expect(noLink).not.toContain('Use hotel DNS for 5 min');
  });

  it('shows the active bypass with its countdown and a restore action', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        carrier: true,
        internet: 'online',
        portal_url: null,
        captive: { dns_bypass: true, restore_in_seconds: 125 },
      },
    );
    expect(body).toContain('Hotel DNS in use');
    expect(body).toContain('Restores automatically in 2:05.');
    expect(body).toContain('Restore DNS now');
    expect(body).not.toContain('Use hotel DNS for 5 min');
  });

  it('keeps an unfinished DNS change visible without offering another change', () => {
    const body = dashboard(
      { state: 'ready' },
      {
        active_interface: 'phy0-sta0',
        uplink_interface: 'phy0-sta0',
        carrier: true,
        internet: 'online',
        portal_url: null,
        captive: { pending: true },
      },
    );
    expect(body).toContain('A DNS change did not finish');
    expect(body).toContain('Retry DNS restore');
    expect(body).not.toContain('Use hotel DNS for 5 min');
    expect(body).not.toContain('Restore DNS now');
  });

  it('offers the wwan renew only when the daemon says it applies', () => {
    const snapshot = {
      active_interface: 'phy0-sta0',
      uplink_interface: 'phy0-sta0',
      carrier: true,
      internet: 'captive',
      portal_url: null,
    } as const;
    expect(dashboard({ state: 'ready' }, snapshot)).not.toContain('Renew hotel connection');
    expect(
      dashboard({ state: 'ready' }, { ...snapshot, captive: { dhcp_renew: 'available' } }),
    ).toContain('Renew hotel connection');
    const blocked = dashboard(
      { state: 'ready' },
      { ...snapshot, internet: 'online', captive: { dhcp_renew: 'blocked' } },
    );
    expect(blocked).toContain('An earlier renew could not prove');
    expect(blocked).toContain('Retry renew');
  });

  describe('without a connected uplink', () => {
    const noRoute = {
      active_interface: null,
      uplink_interface: null,
      carrier: null,
      internet: 'offline',
      portal_url: null,
    } as const;
    const linkDown = { ...noRoute, active_interface: 'eth0', carrier: false };

    it.each([
      ['no default route', noRoute],
      ['a link that is down', linkDown],
    ])('keeps the active bypass restorable with %s', (_name, snapshot) => {
      const body = dashboard(
        { state: 'ready' },
        { ...snapshot, captive: { dns_bypass: true, restore_in_seconds: 125 } },
      );
      expect(body).toContain('No uplink is connected.');
      expect(body).not.toContain('The uplink is connected');
      expect(body).toContain('Restore DNS now');
    });

    it('keeps an unfinished DNS change retryable and offers no renew', () => {
      const body = dashboard(
        { state: 'ready' },
        { ...noRoute, captive: { pending: true, dhcp_renew: 'blocked' } },
      );
      expect(body).toContain('Retry DNS restore');
      expect(body).not.toContain('Retry renew');
    });

    it('shows no card when only a renew is left, until an uplink is back', () => {
      const captive = { dhcp_renew: 'blocked' } as const;
      expect(dashboard({ state: 'ready' }, { ...noRoute, captive })).not.toContain(
        'Hotel WiFi login',
      );
      expect(
        dashboard(
          { state: 'ready' },
          { ...noRoute, active_interface: 'phy0-sta0', carrier: true, captive },
        ),
      ).toContain('Retry renew');
    });
  });
});
