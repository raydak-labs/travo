import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { FailoverStatus } from '../api/gen';
import { getGetFailoverQueryKey } from '../api/gen';
import {
  failoverRefusal,
  failoverRolledBack,
  moveUplink,
  toggleUplink,
  warningText,
} from '../failover';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import FailoverCard from './FailoverCard.svelte';

const base: FailoverStatus = {
  enabled: false,
  uplinks: ['wan', 'wwan'],
  installed: false,
  running: false,
  active: false,
  blocked: false,
  states: [
    { name: 'wan', up: false },
    { name: 'wwan', up: true },
    { name: 'usbtether', up: false },
  ],
  warnings: [],
};

function card(data: Partial<FailoverStatus>) {
  seedQuery(getGetFailoverQueryKey(), { ...base, ...data });
  return render(FailoverCard).body.replace(/<!--.*?-->/g, '');
}

describe('Failover card', () => {
  beforeEach(() => {
    resetQueries();
  });

  it('shows the saved order with liveness and offers to enable', () => {
    const body = card({});
    expect(body.indexOf('1. Ethernet')).toBeLessThan(body.indexOf('2. WiFi'));
    expect(body).toContain('Add USB tethering');
    expect(body).toContain('Enabling installs the mwan3 package');
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: false, disabled: false });
    expect(body, 'liveness only matters once failover runs').not.toContain('status-ok');
  });

  it('shows a running failover with its warnings and no Apply without a change', () => {
    const body = card({
      enabled: true,
      installed: true,
      running: true,
      active: true,
      warnings: [{ section: 'wan', reason: 'adopted' }],
    });
    expect(switchState(body, 'failover-enabled')).toEqual({ checked: true, disabled: false });
    expect(body).toContain('status-ok');
    expect(body).toContain('mwan3 section wan was taken over');
    expect(body).not.toContain('Apply order');
  });

  it('flags an enabled failover that is not running', () => {
    const body = card({ enabled: true, installed: true });
    expect(body).toContain('Enabled, not running');
    expect(body, 'applying again retries it').toContain('Apply order');
  });

  it('lets an unfinished disable be retried', () => {
    const body = card({ installed: true, blocked: true });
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
