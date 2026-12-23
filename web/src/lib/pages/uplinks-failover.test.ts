import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { FailoverStatus } from '../api/gen';
import { getGetFailoverQueryKey, getGetUplinkPriorityQueryKey } from '../api/gen';
import {
  failoverRefusal,
  failoverRolledBack,
  moveUplink,
  toggleUplink,
  warningText,
} from '../failover';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import UplinksCard from './UplinksCard.svelte';

const base: FailoverStatus = {
  enabled: false,
  uplinks: ['wan', 'wwan'],
  installed: false,
  running: false,
  active: false,
  blocked: false,
  states: [
    { name: 'wan', up: false, online: null },
    { name: 'wwan', up: true, online: null },
    { name: 'usbtether', up: false, online: null },
  ],
  warnings: [],
};

const wifi = {
  data: undefined,
  error: null,
  isPending: false,
  isError: false,
  isFetching: false,
  refetch: () => {},
};
const props = { wifi, disconnect: () => {}, connect: () => {}, applyWifi: async () => true };

const on = { enabled: true, installed: true, running: true, active: true };

function card(data: Partial<FailoverStatus>) {
  seedQuery(getGetFailoverQueryKey(), { ...base, ...data });
  seedQuery(getGetUplinkPriorityQueryKey(), { order: ['wwan', 'wan', 'usbtether'] });
  return render(UplinksCard, { props }).body;
}

describe('Failover under the uplinks list', () => {
  beforeEach(() => {
    resetQueries();
  });

  const picked = (body: string, uplink: string) =>
    body.match(new RegExp(`<button[^>]*id="failover-${uplink}"[^>]*>`))?.[0] ?? '';

  it('lists the uplinks in priority order with the ones that take part checked', () => {
    const body = card({});
    expect(body.indexOf('1. WiFi')).toBeLessThan(body.indexOf('2. Ethernet'));
    expect(picked(body, 'wan')).toContain('aria-checked="true"');
    expect(picked(body, 'usbtether')).toContain('aria-checked="false"');
    expect(body).toContain('Enabling installs the mwan3 package');
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: false, disabled: false });
    expect(body, 'liveness only matters once failover runs').not.toContain('status-ok');
  });

  it('offers to apply when the running order differs from the uplink priority', () => {
    expect(card({ ...on, uplinks: ['wan', 'wwan'] })).toContain('Apply change');
  });

  it.each(['pending', 'error'])('applies nothing while the uplink priority is %s', (state) => {
    if (state === 'error') seedQueryError(getGetUplinkPriorityQueryKey(), 'Unavailable.');
    const withFailover = (data: Partial<FailoverStatus>) => {
      seedQuery(getGetFailoverQueryKey(), { ...base, ...data });
      return render(UplinksCard, { props }).body;
    };
    const running = withFailover({ ...on, uplinks: ['wwan', 'wan'] });
    expect(running).not.toContain('Apply change');
    expect(picked(running, 'usbtether')).toContain(' disabled=""');
    expect(switchState(running, 'failover-enabled'), 'off stays possible').toEqual({
      checked: true,
      disabled: false,
    });
    expect(switchState(withFailover({}), 'failover-enabled')).toEqual({
      checked: false,
      disabled: true,
    });
  });

  it('says why failover cannot be turned on with one uplink', () => {
    const body = card({ uplinks: ['wan'] });
    expect(body).toContain('Tick at least two uplinks.');
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: false, disabled: true });
    expect(card({})).not.toContain('Tick at least two uplinks.');
  });

  it('shows a running failover with its warnings and no Apply without a change', () => {
    const body = card({
      enabled: true,
      installed: true,
      running: true,
      active: true,
      uplinks: ['wwan', 'wan'],
      warnings: [{ section: 'wan', reason: 'adopted' }],
    });
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: true, disabled: false });
    expect(body).toContain('status-ok');
    expect(body).toContain('mwan3 section wan was taken over');
    expect(body).not.toContain('Apply change');
    expect(body).not.toContain('Try again');
  });

  it('flags an enabled failover that is not running', () => {
    const body = card({ enabled: true, installed: true, uplinks: ['wwan', 'wan'] });
    expect(body).toContain('Enabled, not running');
    expect(body, 'applying again retries it').toContain('Try again');
  });

  it('lets an unfinished change be turned off or tried again', () => {
    const body = card({ installed: true, blocked: true, uplinks: ['wwan', 'wan'] });
    expect(body).toContain('Try again');
    expect(body).toContain('Last change unfinished');
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: true, disabled: false });
  });
});

describe('failover helpers', () => {
  it('moves and toggles uplinks', () => {
    expect(moveUplink(['wan', 'wwan', 'usbtether'], 2, -1)).toEqual(['wan', 'usbtether', 'wwan']);
    expect(moveUplink(['wan', 'wwan'], 0, -1)).toEqual(['wan', 'wwan']);
    expect(toggleUplink(['wan', 'wwan'], 'usbtether')).toEqual(['wan', 'wwan', 'usbtether']);
    expect(toggleUplink(['wan', 'wwan'], 'wan')).toEqual(['wwan']);
  });

  it('maps refusals and warnings', () => {
    expect(failoverRefusal('failover_offline').error).toContain('working internet connection');
    expect(failoverRefusal('failover_tailscale_conflict').error).toContain('did not finish');
    expect(failoverRefusal('failover_exit_node_conflict').error).toContain('exit node');
    expect(failoverRefusal('failover_no_space').error).toContain('free flash');
    expect(failoverRolledBack({ reason: 'tailscale' })).toContain('Tailscale did not come back');
    expect(failoverRefusal('failover_same_subnet').error).toContain('same network');
    expect(failoverRefusal('failover_same_metric').error).toContain('Join the WiFi uplink again');
    expect(failoverRefusal('failover_mangle_incompatible').error).toContain('firewall');
    expect(failoverRefusal('failover_no_change').message).toBeDefined();
    expect(failoverRolledBack({})).toBe('Failover did not verify; the previous settings are back.');
    expect(failoverRolledBack({ reason: 'hook', detail: 'mwan3_hook missing' })).toBe(
      'Failover did not verify: mwan3 could not hook into the firewall (mwan3_hook missing). The previous settings are back.',
    );
    expect(failoverRefusal('x').error).toContain('Enabling again retries it');
    expect(warningText({ section: 'travo_m_wwan', reason: 'stale_edited' })).toContain(
      'kept, unused',
    );
  });
});
