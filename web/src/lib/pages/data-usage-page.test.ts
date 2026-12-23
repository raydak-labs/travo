import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { dataUsageError } from '../api/data-usage';
import type { DataUsageView } from '../api/gen';
import { getGetDataUsageQueryKey } from '../api/gen';
import {
  bytesToGib,
  dailyTraffic,
  gibToBytes,
  recentEvents,
  usageSummary,
  usedPercent,
} from '../data-usage';
import { resetQueries, seedQuery } from '../query.test-helper';
import type { StatusKind } from '../ui/status';
import DataUsage from './DataUsage.svelte';
import DataUsageCharts from './DataUsageCharts.svelte';
import DataUsageLink from './DataUsageLink.svelte';
import DataUsageLog from './DataUsageLog.svelte';

const GIB = 1024 ** 3;

describe('data usage page', () => {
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

  it('shows the budget state, the billing period, the daily traffic and the uptime log', () => {
    seedQuery(getGetDataUsageQueryKey(), base);
    const body = render(DataUsage).body;
    expect(body).toContain('9.0 GB of 10.0 GB (90%)');
    expect(body).toContain('5 Nov – 4 Dec');
    expect(body).toContain('8.0 GB down · 1.0 GB up');
    expect(body).toContain('Edit budget');
    expect(body).toContain('aria-roledescription="chart"');
    expect(body).toContain('Router started');
  });

  it('describes each chart in words and names the uplinks in the log', () => {
    const body =
      render(DataUsageCharts, { props: { view: base } }).body +
      render(DataUsageLog, { props: { view: base } }).body;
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
    expect(render(DataUsage).body).not.toContain('data-slot="badge"');
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'exceeded' });
    expect(render(DataUsage).body).toContain('status-danger');
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'off' });
    expect(render(DataUsage).body).not.toContain('data-slot="progress"');
  });

  it('offers the reset only for an unreadable budget file', () => {
    seedQuery(getGetDataUsageQueryKey(), { ...base, budget_state: 'unreadable' });
    expect(render(DataUsage).body).toContain('Reset budget');
    seedQuery(getGetDataUsageQueryKey(), base);
    expect(render(DataUsage).body).not.toContain('Reset budget');
  });

  it.each<[string, Partial<DataUsageView>, string, StatusKind | undefined]>([
    ['the budget', { budget_state: 'ok' }, '9.0 GB of 10.0 GB (90%)', undefined],
    ['a passed threshold', {}, '9.0 GB of 10.0 GB (90%)', 'warn'],
    ['a used up budget', { budget_state: 'exceeded' }, '9.0 GB of 10.0 GB (90%)', 'danger'],
    ['an unreadable budget', { budget_state: 'unreadable' }, 'Budget file unreadable', 'warn'],
    ['the total without a budget', { budget_state: 'off' }, '9.0 GB used', undefined],
    [
      'memory only',
      { budget_state: 'off', persistence: 'degraded' },
      'History is not being saved',
      'warn',
    ],
  ])('sums up %s in one line on the Internet page', (_name, over, text, kind) => {
    const summary = usageSummary({ ...base, ...over });
    expect(summary.text).toContain(text);
    expect(summary.kind).toBe(kind);
    seedQuery(getGetDataUsageQueryKey(), { ...base, ...over });
    const body = render(DataUsageLink).body;
    expect(body).toContain(summary.text);
    expect(body).toContain('#/internet/usage');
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
