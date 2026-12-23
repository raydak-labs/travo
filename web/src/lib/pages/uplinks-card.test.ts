import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { UplinkPriority } from '../api/gen';
import { getGetUplinkPriorityQueryKey } from '../api/gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import {
  sameUplinkOrder,
  uplinkPriorityRefusal,
  uplinkPriorityRolledBack,
} from '../uplink-priority';
import UplinksCard from './UplinksCard.svelte';

const wifi = {
  data: { radios: [], stas: [], aps: [] },
  error: null,
  isPending: false,
  isError: false,
  isFetching: false,
  refetch: () => {},
};
const props = { wifi, disconnect: () => {}, connect: () => {}, applyWifi: async () => true };

function card(data: UplinkPriority) {
  seedQuery(getGetUplinkPriorityQueryKey(), data);
  return render(UplinksCard, { props }).body;
}

describe('UplinksCard', () => {
  beforeEach(() => {
    resetQueries();
  });

  it('renders the three uplinks in configured order without raw metric numbers', () => {
    const body = card({ order: ['wwan', 'wan', 'usbtether'] });
    expect(body).toContain('Uplinks');
    expect(body.indexOf('1. WiFi')).toBeLessThan(body.indexOf('2. Ethernet'));
    expect(body.indexOf('2. Ethernet')).toBeLessThan(body.indexOf('3. USB tethering'));
    expect(body, 'nothing to apply without a change').not.toContain('Apply order');
    const text = body.replace(/<(?:"[^"]*"|[^">])*>/g, ' ');
    expect(text).not.toMatch(/\bmetric\b/i);
    expect(text).not.toMatch(/\b(10|20|30)\b/);
  });
});

describe('UplinksCard without the saved order', () => {
  it('keeps every uplink reachable and shows the error', () => {
    resetQueries();
    seedQueryError(getGetUplinkPriorityQueryKey(), 'Uplink priority is unavailable.');
    const body = render(UplinksCard, { props }).body;
    expect(body).toContain('Uplink priority is unavailable.');
    expect(body).toContain('aria-label="WAN settings"');
    expect(body).not.toContain('1. ');
    expect(body, 'no order to change').not.toContain('Move Ethernet down');
  });
});

describe('uplink priority helpers', () => {
  it('compares uplink orders', () => {
    expect(sameUplinkOrder(['wan', 'wwan', 'usbtether'], ['wan', 'wwan', 'usbtether'])).toBe(true);
    expect(sameUplinkOrder(['wan', 'wwan', 'usbtether'], ['wwan', 'wan', 'usbtether'])).toBe(false);
  });

  it('maps refusals and rollback messages', () => {
    expect(uplinkPriorityRefusal('uplink_priority_no_change').message).toBeDefined();
    expect(uplinkPriorityRefusal('validation').error).toContain('three uplinks');
    expect(uplinkPriorityRefusal('failover_conflict').error).toContain('mwan3');
    expect(uplinkPriorityRefusal('transaction_pending').error).toBeDefined();
    expect(uplinkPriorityRefusal('other').error).toContain('Try again');
    expect(uplinkPriorityRolledBack({})).toBe(
      'Uplink priority did not verify; the previous order is back.',
    );
    expect(uplinkPriorityRolledBack({ reason: 'hook', detail: 'mwan3_hook missing' })).toContain(
      'mwan3 could not hook into the firewall',
    );
  });
});
