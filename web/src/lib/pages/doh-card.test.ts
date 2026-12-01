import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { dohError, validDoH } from '../api/doh';
import { getAdGuardDohQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import DoHCard from './DoHCard.svelte';

describe('DoH card', () => {
  beforeEach(resetQueries);
  it('shows whether the upstream is encrypted', () => {
    seedQuery(getAdGuardDohQueryKey(), {
      upstreams: ['https://dns10.quad9.net/dns-query'],
      encrypted: true,
    });
    const body = render(DoHCard).body;
    expect(body).toContain('Encrypted upstream');
    expect(body).toContain('Cloudflare');
    expect(body).toContain('Encrypts the lookups AdGuard Home sends upstream.');
    expect(body).toContain('aria-label="More about DNS over HTTPS"');
    expect(body).not.toContain('captive-portal bypass');
  });

  it('validates like the daemon', () => {
    expect(validDoH('https://dns.google/dns-query')).toBe(true);
    for (const bad of [
      'http://dns.google/q',
      'https://u:p@dns.google/q',
      'https://dns.google/q?x=1',
      'tls://a',
      '',
    ]) {
      expect(validDoH(bad)).toBe(false);
    }
    expect(dohError('doh_upstream_unreachable')).toContain('nothing was changed');
  });
});
