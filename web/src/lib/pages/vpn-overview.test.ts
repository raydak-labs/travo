import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  getGetTailscaleQueryKey,
  getGetVpnProfilesQueryKey,
  getGetVpnStatusQueryKey,
} from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { tailscale } from '../topology.test-inputs';
import { switchState } from '../ui/switch-html.test-helper';
import VPN from './VPN.svelte';

// The traffic rules have their own tests.
vi.mock('./VPNKillSwitchRow.svelte', () => ({ default: () => {} }));
vi.mock('./VPNSplitRow.svelte', () => ({ default: () => {} }));
vi.mock('./VPNDNSRow.svelte', () => ({ default: () => {} }));

function page(profiles: unknown, tunnel: string, ts: unknown) {
  seedQuery(getGetVpnStatusQueryKey(), {
    state: tunnel,
    stale: false,
    observed_at: '',
    handshake_age_seconds: null,
    profile_id: null,
    rx_bytes: null,
    tx_bytes: null,
    uptime_seconds: null,
  });
  seedQuery(getGetTailscaleQueryKey(), ts);
  seedQuery(getGetVpnProfilesQueryKey(), profiles);
  return render(VPN).body.replace(/<!--[^>]*-->/g, '');
}
const tailscaleRow = (body: string) => {
  const start = body.indexOf('href="#/vpn/tailscale"');
  return body.slice(start, body.indexOf('data-slot="settings-row"', start));
};

describe('VPN overview', () => {
  beforeEach(resetQueries);

  it('links each VPN to its page and says why WireGuard cannot start', () => {
    const body = page({ profiles: [], selected_id: null }, 'disabled', { installed: false });
    expect(body).toContain('href="#/vpn/wireguard"');
    expect(body).toContain('href="#/vpn/tailscale"');
    expect(body).toContain('No profile yet');
    expect(switchState(body, 'vpn-tunnel-switch')).toEqual({ checked: false, disabled: true });
    expect(body).toContain('Not installed');
  });

  it('turns WireGuard on from the switch once a profile is chosen', () => {
    const body = page(
      { profiles: [{ id: 'p1', name: 'Mullvad DE' }], selected_id: 'p1' },
      'connected',
      { installed: true, running: true, backend_state: 'Running' },
    );
    // Not recorded which profile runs: the selected one may be another.
    expect(body).not.toContain('Mullvad DE');
    expect(switchState(body, 'vpn-tunnel-switch')).toEqual({ checked: true, disabled: false });
    expect(body).toContain('Connected');
  });

  it('offers the Tailscale page to install it, without a switch, when absent', () => {
    const row = tailscaleRow(page({ profiles: [], selected_id: null }, 'disabled', tailscale));
    expect(row).toContain('Not installed · Open to install');
    expect(row).not.toContain('data-slot="badge"');
    expect(row).not.toContain('role="switch"');
  });

  it('switches an installed Tailscale without a separate state chip', () => {
    const installed = { ...tailscale, installed: true, version: '1.104.1' };
    const on = tailscaleRow(
      page({ profiles: [], selected_id: null }, 'disabled', {
        ...installed,
        running: true,
        backend_state: 'Running',
      }),
    );
    expect(on).toMatch(/data-slot="item-description"[\s\S]*?>Connected<\/p>/);
    expect(on).not.toContain('data-slot="badge"');
    expect(switchState(on, 'vpn-tailscale-switch')).toEqual({ checked: true, disabled: false });
    const off = tailscaleRow(page({ profiles: [], selected_id: null }, 'disabled', installed));
    expect(off).toMatch(/data-slot="item-description"[\s\S]*?>Off<\/p>/);
    expect(switchState(off, 'vpn-tailscale-switch')).toEqual({ checked: false, disabled: false });
  });

  it('names an interrupted Tailscale change; only an unfinished install keeps the switch off', () => {
    const interrupted = { ...tailscale, installed: true, busy: true, blocked: true };
    const profiles = { profiles: [], selected_id: null };
    const change = tailscaleRow(page(profiles, 'disabled', interrupted));
    expect(change).toContain('Off · Last change unfinished');
    expect(switchState(change, 'vpn-tailscale-switch')).toEqual({
      checked: false,
      disabled: false,
    });
    const install = tailscaleRow(
      page(profiles, 'disabled', { ...interrupted, install_unfinished: true }),
    );
    expect(switchState(install, 'vpn-tailscale-switch')).toEqual({
      checked: false,
      disabled: true,
    });
  });
});
