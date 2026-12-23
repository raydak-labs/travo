import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { dataUsageError } from '../api/data-usage';
import type { DataUsageView } from '../api/gen';
import { getGetDataUsageQueryKey } from '../api/gen';
import { bytesToGib, dailyTraffic, gibToBytes, recentEvents, usedPercent } from '../data-usage';
import { resetQueries, seedQuery } from '../query.test-helper';
import DataUsageCard from './DataUsageCard.svelte';
import DataUsageDetails from './DataUsageDetails.svelte';

const GIB = 1024 ** 3;

describe('data usage card', () => {
  beforeEach(resetQueries);
  const base: DataUsageView = {
    persistence: 'ok',
    budget: {
      enabled: true,
      limit_bytes: 10 * GIB,
      warn_percent: 80,
      start_day: 5,
      uplinks: ['wwan'],
    },
    budget_state: 'warning',
    budget_used_bytes: 9 * GIB,
    today: { start: '2026-11-19', end: '2026-11-20', uplinks: [] },
    billing_period: {
      start: '2026-11-05',
      end: '2026-12-05',
      uplinks: [{ name: 'wwan', rx_bytes: 8 * GIB, tx_bytes: GIB }],
    },
    days: [
      { date: '2026-11-17', uplinks: [{ name: 'wwan', rx_bytes: 7, tx_bytes: 3 }] },
      { date: '2026-11-19', uplinks: [{ name: 'wwan', rx_bytes: 2, tx_bytes: 1 }] },
    ],
    retention_hours: 168,
    uptime: {
      events: [
        { at: 1763500000, kind: 'boot' },
        { at: 1763510000, kind: 'down', uplink: 'wwan' },
      ],
      availability: [{ name: 'wwan', up_samples: 9, samples: 10 }],
    },
  };

  it('shows the budget state and the billing period, the rest behind Show details', () => {
    seedQuery(getGetDataUsageQueryKey(), base);
    const body = render(DataUsageCard).body;
    expect(body).toContain('9.0 GB of 10.0 GB (90%)');
    expect(body).toContain('2026-11-05 to before 2026-12-05');
    expect(body).toContain('8.0 GB down · 1.0 GB up');
    expect(body).toContain('Edit budget');
    expect(body).toContain('Show details');
    expect(body).not.toContain('aria-roledescription="chart"');
    expect(body).not.toContain('Router started');
  });

  it('details: shows the daily traffic and the uptime log', () => {
    const body = render(DataUsageDetails, { props: { view: base } }).body;
    expect(body).toContain('WiFi uplink (wwan) up in 90% of samples');
    expect(body).toContain('WiFi uplink (wwan) down');
    expect(body).toContain('Router started');
    expect(body).toContain('Daily traffic · WiFi uplink (wwan)');
    expect(body).toContain('role="group" aria-roledescription="chart"');
    expect(body).toContain('aria-label="Daily traffic · WiFi uplink (wwan)"');
    expect(body).toContain('aria-live="polite"');
    expect(body).toContain('>Down</span>');
    expect(body).toContain(
      'Down: min 2 B, max 7 B, last 2 B; Up: min 1 B, max 3 B, last 1 B Use left and right arrow keys to inspect values.',
    );
  });

  it('fills the budget chip only once the threshold is passed', () => {
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'ok' });
    expect(render(DataUsageCard).body).not.toContain('data-slot="badge"');
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'exceeded' });
    expect(render(DataUsageCard).body).toContain('status-danger');
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'off' });
    expect(render(DataUsageCard).body).not.toContain('data-slot="progress"');
  });

  it('offers the reset only for an unreadable budget file', () => {
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'unreadable' });
    expect(render(DataUsageCard).body).toContain('Reset budget');
    seedQuery(getGetDataUsageQueryKey(), base);
    expect(render(DataUsageCard).body).not.toContain('Reset budget');
  });

  it('derives the series and conversions', () => {
    const day = (d: number) => Date.UTC(2026, 10, d) / 1000;
    expect(dailyTraffic(base.days, 'wwan')).toEqual({
      timestamps: [day(17), day(18), day(19)],
      rx: [7, null, 2],
      tx: [3, null, 1],
    });
    expect(dailyTraffic(base.days, 'wan')).toEqual({
      timestamps: [day(17), day(18), day(19)],
      rx: [0, null, 0],
      tx: [0, null, 0],
    });
    expect(dailyTraffic([], 'wan')).toEqual({ timestamps: [], rx: [], tx: [] });
    expect(usedPercent(9, 10)).toBe(90);
    expect(usedPercent(5, 0)).toBe(0);
    expect(bytesToGib(gibToBytes(12.5))).toBe(12.5);
    expect(recentEvents(base.uptime.events)[0]?.kind).toBe('down');
    expect(dataUsageError('data_budget_unreadable')).toContain('unreadable');
  });
});
