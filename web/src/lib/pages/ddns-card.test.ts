import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { ddnsError, ddnsRequest } from '../api/ddns';
import type { DdnsView } from '../api/gen';
import { getDdnsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import DDNSCard from './DDNSCard.svelte';

describe('DDNS card', () => {
  beforeEach(resetQueries);
  const base: DdnsView = {
    installed: true,
    enabled: true,
    service: 'duckdns.org',
    domain: 'trip.duckdns.org',
    username: '',
    password_set: true,
    registered_ip: '203.0.113.7',
    services: ['duckdns.org', 'dynv6.com'],
  };

  it('offers the install when the package is absent', () => {
    seedQuery(getDdnsQueryKey(), { ...base, installed: false, services: [] });
    expect(render(DDNSCard).body).toContain('Install ddns-scripts');
  });

  it('shows the chosen provider in the select and never a stored token', () => {
    seedQuery(getDdnsQueryKey(), base);
    const body = render(DDNSCard).body;
    // The provider list opens in a popover; the closed trigger shows the current choice.
    expect(body).toMatch(/data-slot="select-trigger"[\s\S]*?duckdns\.org/);
    expect(body).toContain('Registered address 203.0.113.7');
    expect(body).toContain('Stored; leave empty to keep');
  });

  it('builds the strict body', () => {
    expect(
      ddnsRequest({
        enabled: true,
        service: 'duckdns.org',
        domain: ' a.duckdns.org ',
        username: ' ',
        password: '',
      }),
    ).toEqual({ enabled: true, service: 'duckdns.org', domain: 'a.duckdns.org' });
    expect(ddnsError('ddns_not_installed')).toContain('not installed');
  });
});
