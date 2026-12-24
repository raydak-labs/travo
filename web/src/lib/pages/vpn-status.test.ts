import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TunnelStatus } from '../api/gen';
import { getGetVpnProfilesQueryKey, getGetVpnStatusQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import WireGuard from './WireGuard.svelte';

function vpn(status: TunnelStatus) {
  seedQuery(getGetVpnStatusQueryKey(), status);
  return render(WireGuard).body;
}

function snapshot(state: TunnelStatus['state']): TunnelStatus {
  return {
    state,
    stale: false,
    observed_at: '2026-11-13T22:47:16Z',
    handshake_age_seconds: null,
    profile_id: null,
    rx_bytes: null,
    tx_bytes: null,
    uptime_seconds: null,
  };
}

describe('WireGuard tunnel status', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
    seedQuery(getGetVpnProfilesQueryKey(), {
      profiles: [{ id: 'p1', name: 'Home' }],
      selected_id: 'p1',
    });
  });

  it.each([
    ['disabled', 'Off'],
    ['configured', 'Profile ready'],
    ['enabled_not_up', 'Interface down'],
    ['no_handshake', 'No handshake'],
    ['connected', 'Connected'],
  ] as const)('renders %s as %s', (state, label) => {
    const body = vpn(snapshot(state));
    expect(body).toContain(label);
  });

  it('renders handshake age', () => {
    const body = vpn({ ...snapshot('connected'), handshake_age_seconds: 14 });
    expect(body).toContain('Last handshake');
    expect(body).toContain('&lt;1m ago');
  });

  it('renders the stale badge with a last good value', () => {
    const body = vpn({ ...snapshot('connected'), stale: true });
    expect(body).toContain('Last known value');
    expect(body).toContain('Connected');
  });

  it('puts the tunnel label, state and switch in one header toggle', () => {
    const body = vpn(snapshot('connected')).replace(/<!--[^>]*-->/g, '');
    const header = body.slice(body.indexOf('data-slot="header-toggle"'), body.indexOf('</header>'));
    expect(header).toMatch(/<label[^>]*for="wireguard-tunnel-switch"[^>]*>Tunnel<\/label>/);
    expect(header).toContain('Connected');
    expect(switchState(header, 'wireguard-tunnel-switch')).toEqual({
      checked: true,
      disabled: false,
    });
  });

  it('disables the header switch while the tunnel state is stale', () => {
    const body = vpn({ ...snapshot('connected'), stale: true });
    expect(switchState(body, 'wireguard-tunnel-switch')).toEqual({ checked: true, disabled: true });
  });

  it('switches no profile while the tunnel state is old', () => {
    const use = (stale: boolean) =>
      vpn({ ...snapshot('configured'), stale }).match(/<button[^>]*aria-label="Use [^>]*>/)?.[0];
    seedQuery(getGetVpnProfilesQueryKey(), {
      profiles: [
        { id: 'p1', name: 'Home' },
        { id: 'p2', name: 'Office' },
      ],
      selected_id: 'p2',
    });
    expect(use(false)).not.toContain(' disabled=""');
    expect(use(true)).toContain(' disabled=""');
  });

  describe('while the tunnel runs another profile than the selected one', () => {
    beforeEach(() =>
      seedQuery(getGetVpnProfilesQueryKey(), {
        profiles: [
          { id: 'p1', name: 'Home' },
          { id: 'p2', name: 'Office' },
        ],
        selected_id: 'p2',
      }),
    );

    it('names the one in use and offers both ways out', () => {
      const body = vpn({ ...snapshot('connected'), profile_id: 'p1' });
      expect(body).toContain('The tunnel still uses Home');
      expect(body).toContain('Switch to Office');
      expect(body).toContain('Keep Home');
    });

    it('says so when the one in use was deleted', () => {
      const body = vpn({ ...snapshot('connected'), profile_id: 'gone' });
      expect(body).toContain('The tunnel still uses a deleted profile');
      expect(body).not.toContain('Keep ');
    });

    it('never guesses for a tunnel applied before the profile was recorded', () => {
      const body = vpn(snapshot('connected'));
      expect(body).toContain('Unknown');
      // Using the selected one again records it, so there must be a way to.
      expect(body).toContain('aria-label="Switch to Office"');
      expect(body).not.toContain('still uses');
    });

    it('shows nothing about a connection while the tunnel is off', () => {
      const body = vpn({ ...snapshot('configured') });
      expect(body).not.toContain('Up for');
      expect(body).not.toContain('still uses');
    });
  });
});
