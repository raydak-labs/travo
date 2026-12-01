import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TunnelStatus } from '../api/gen';
import {
  getVpnProfilesQueryKey,
  getVpnStatusQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import WireGuard from './WireGuard.svelte';

function vpn(status: TunnelStatus) {
  seedQuery(getVpnStatusQueryKey(), status);
  return render(WireGuard).body;
}

function snapshot(state: TunnelStatus['state']): TunnelStatus {
  return {
    state,
    stale: false,
    observed_at: '2026-11-13T22:47:16Z',
    handshake_age_seconds: null,
  };
}

describe('WireGuard tunnel status', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
    seedQuery(getVpnProfilesQueryKey(), {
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
    expect(body).toContain('Last handshake &lt;1m ago');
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
});
