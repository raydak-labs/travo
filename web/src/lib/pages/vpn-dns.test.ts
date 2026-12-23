import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { DNSStatus } from '../api/gen';
import { getGetVpndnsQueryKey } from '../api/gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import type { LoadStatus } from '../ui/load-status';
import VPNDNSCard from './VPNDNSRow.svelte';

function card(data: DNSStatus | undefined, status: LoadStatus = { state: 'ready' }) {
  if (status.state === 'error') seedQueryError(getGetVpndnsQueryKey(), status.message, data);
  else seedQuery(getGetVpndnsQueryKey(), data);
  return render(VPNDNSCard).body;
}

const active: DNSStatus = {
  layer: 'active',
  resolvers: ['10.64.0.1'],
  effective: ['10.64.0.1'],
  top: 'vpn',
};

describe('VPN DNS card', () => {
  beforeEach(() => {
    resetQueries();
  });

  it('shows the active layer and its resolvers', () => {
    const body = card(active);
    expect(body).toContain('Through the tunnel');
    expect(body).toContain('10.64.0.1');
    expect(body).toContain('Verify');
    expect(body).not.toContain('Overridden');
  });

  it('names a higher layer that overrides the tunnel resolvers', () => {
    expect(card({ ...active, top: 'adguard' })).toContain('Overridden by AdGuard Home');
  });

  it('shows inactive and failed layers', () => {
    const inactive = card({ layer: 'inactive', resolvers: [], effective: [], top: null });
    expect(inactive).toContain('Through the uplink');
    expect(inactive).toContain('The profile sets no DNS servers.');
    expect(card({ ...active, layer: 'failed' })).toContain('DNS change did not finish');
  });

  it('warns about DNS outside the tunnel only while the tunnel is up', () => {
    seedQuery(getGetVpndnsQueryKey(), {
      layer: 'inactive',
      resolvers: [],
      effective: [],
      top: null,
    });
    expect(render(VPNDNSCard).body).not.toContain('status-warn');
    const leak = render(VPNDNSCard, { props: { connected: true } }).body;
    expect(leak).toContain('status-warn');
    expect(leak).toContain('Bypasses the VPN');
    seedQuery(getGetVpndnsQueryKey(), {
      layer: 'inactive',
      resolvers: [],
      effective: [],
      top: 'adguard',
    });
    const adguard = render(VPNDNSCard, { props: { connected: true } }).body;
    expect(adguard, 'AdGuard Home answers with its own upstreams').not.toContain('status-warn');
    expect(adguard).toContain('Answered by AdGuard Home');
  });

  it('shows unavailable status', () => {
    const body = card(undefined, { state: 'error', message: 'VPN DNS status unavailable' });
    expect(body).toContain('VPN DNS status unavailable');
  });
});
