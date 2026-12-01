import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { DnsStatus } from '../api/gen';
import { getVpndnsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import type { LoadStatus } from '../ui/load-status';
import VPNDNSCard from './VPNDNSRow.svelte';

function card(data: DnsStatus | undefined, status: LoadStatus = { state: 'ready' }) {
  if (status.state === 'error') seedQueryError(getVpndnsQueryKey(), status.message, data);
  else seedQuery(getVpndnsQueryKey(), data);
  return render(VPNDNSCard).body;
}

const active: DnsStatus = {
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
    expect(body).toContain('Verify DNS');
    expect(body).not.toContain('Overridden');
  });

  it('names a higher layer that overrides the tunnel resolvers', () => {
    expect(card({ ...active, top: 'adguard' })).toContain('Overridden by adguard');
  });

  it('shows inactive and failed layers', () => {
    const inactive = card({ layer: 'inactive', resolvers: [], effective: [], top: null });
    expect(inactive).toContain('Uplink DNS');
    expect(inactive).toContain('None in profile');
    expect(card({ ...active, layer: 'failed' })).toContain('DNS change did not finish');
  });

  it('shows unavailable status', () => {
    const body = card(undefined, { state: 'error', message: 'VPN DNS status unavailable' });
    expect(body).toContain('VPN DNS status unavailable');
  });
});
