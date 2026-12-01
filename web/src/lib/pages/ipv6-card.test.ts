import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getIpv6SettingsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { ipv6Refusal } from '../api/ipv6';
import { resetQueries, seedQuery } from '../query.test-helper';
import IPv6Card from './IPv6Card.svelte';

describe('IPv6 card', () => {
  beforeEach(resetQueries);
  it('offers the opposite of the current state', () => {
    seedQuery(getIpv6SettingsQueryKey(), { enabled: true });
    const body = render(IPv6Card).body;
    expect(body).toContain('IPv6 on');
    expect(body).toContain('Turn IPv6 off');
  });

  it('maps refusals by code', () => {
    expect(ipv6Refusal('ipv6_vpn_leak').error).toContain('VPN');
    expect(ipv6Refusal('ipv6_no_change').message).toBeDefined();
  });
});
