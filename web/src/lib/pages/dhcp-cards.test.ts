import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetDhcpSettingsQueryKey, getListDnsNamesQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import DHCPServerCard from './DHCPServerCard.svelte';
import DNSNamesCard from './DNSNamesCard.svelte';

describe('DHCP server card', () => {
  beforeEach(resetQueries);
  it('shows the pool on the committed subnet', () => {
    seedQuery(getGetDhcpSettingsQueryKey(), {
      enabled: true,
      start: 100,
      limit: 150,
      leasetime: '12h',
      subnet: '192.168.1.0/24',
      first: '192.168.1.100',
      last: '192.168.1.249',
      callerLease: true,
    });
    const body = render(DHCPServerCard).body;
    expect(body).toContain('Pool 192.168.1.100 – 192.168.1.249 in 192.168.1.0/24');
    expect(body, 'nothing to save yet').not.toContain('Save DHCP settings');
    expect(body).not.toContain('The DHCP server is off');
  });

  it('warns while the server is off', () => {
    seedQuery(getGetDhcpSettingsQueryKey(), {
      enabled: false,
      start: 100,
      limit: 150,
      leasetime: '12h',
      callerLease: false,
    });
    const body = render(DHCPServerCard).body;
    expect(body).toContain('The DHCP server is off');
    expect(body).not.toContain('Pool 192');
  });
});

describe('local DNS names card', () => {
  beforeEach(resetQueries);
  it('lists entries; only Travo entries are removable', () => {
    seedQuery(getListDnsNamesQueryKey(), {
      names: [
        { id: 'travo_dns_1', names: ['nas'], ip: '192.168.1.20', owned: true },
        { id: 'cfg0ab', names: ['router', 'gw'], ip: '192.168.1.1', owned: false },
      ],
    });
    const body = render(DNSNamesCard).body;
    expect(body).toContain('aria-label="Remove nas"');
    expect(body).not.toContain('aria-label="Remove router gw"');
    expect(body).toContain('Set in LuCI');
    expect(body).toContain('192.168.1.20');
  });

  it('empty: says so', () => {
    seedQuery(getListDnsNamesQueryKey(), { names: [] });
    expect(render(DNSNamesCard).body).toContain('No local DNS names yet');
  });
});
