import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { OpenWrtCheck } from '../api/gen';
import { getOpenWrtUpdatesQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import SystemOpenWrtCard from './SystemOpenWrtCard.svelte';

const checked: OpenWrtCheck = {
  checked_at: '2026-11-18T10:00:00Z',
  target: 'qualcommax/ipq60xx',
  current: '25.12.3',
  in_series: '25.12.6',
  next_series: '',
  package_manager: 'apk',
  lists_refreshed: false,
  packages_read: true,
  packages: [{ name: 'dnsmasq', installed: '2.93-r1', available: '2.93-r2' }],
};

describe('OpenWrt updates card', () => {
  beforeEach(resetQueries);
  it('shows the last result, the packages and the LuCI link', () => {
    seedQuery(getOpenWrtUpdatesQueryKey(), checked);
    const body = render(SystemOpenWrtCard).body;
    expect(body).toContain('25.12.6');
    expect(body).toContain('1 packages can be upgraded');
    expect(body).toMatch(
      /data-slot="collapsible-trigger"[\s\S]*?aria-expanded="false"[\s\S]*?1 packages can be upgraded/,
    );
    expect(body).toContain('dnsmasq');
    expect(body).toContain('Open LuCI attended sysupgrade');
    expect(body).toContain('Check now');
  });

  it('says when no check ran yet', () => {
    seedQuery(getOpenWrtUpdatesQueryKey(), { ...checked, checked_at: null, packages: [] });
    expect(render(SystemOpenWrtCard).body).toContain('Not since the service started');
  });
});
