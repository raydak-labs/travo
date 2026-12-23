import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { StatsHistoryBody } from '../api/gen';
import { getGetStatsHistoryQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import StatsHistoryCard from './StatsHistoryCard.svelte';

const body = (extra: Partial<StatsHistoryBody>): StatsHistoryBody => ({
  interval_seconds: 600,
  retention_hours: 168,
  persistence: 'ok',
  points: [],
  ...extra,
});

describe('stats history card', () => {
  beforeEach(resetQueries);
  it('charts Down and Up per uplink, clients and uptime with min/max/last summaries', () => {
    seedQuery(
      getGetStatsHistoryQueryKey({ hours: 24 }),
      body({
        points: [
          {
            at: 1_000_000,
            uptime_seconds: 7200,
            clients: 2,
            uplinks: [{ name: 'wwan', rx_bytes: 2048, tx_bytes: 1024 }],
            up: ['wwan'],
          },
          {
            at: 1_000_600,
            uptime_seconds: 60,
            clients: 5,
            uplinks: [{ name: 'wwan', rx_bytes: 1024, tx_bytes: 0 }],
            up: ['wwan'],
          },
        ],
      }),
    );
    const html = render(StatsHistoryCard).body;
    expect(html).toMatch(/aria-label="Time range"[^>]*role="group"/);
    expect(html).toMatch(
      /role="radio"[^>]*data-state="on"[^>]*aria-checked="true"[^>]*>(<!---->)?24 hours</,
    );
    expect(html).toMatch(
      /role="radio"[^>]*data-state="off"[^>]*aria-checked="false"[^>]*>(<!---->)?7 days</,
    );
    expect(html).toContain('Traffic · WiFi uplink (wwan)');
    expect(html).toContain('4.0 KB in range');
    expect(html.match(/aria-roledescription="chart"/g)).toHaveLength(3);
    expect(html).toContain('role="group" aria-roledescription="chart"');
    expect(html).toContain('tabindex="0"');
    expect(html).toContain('aria-label="Traffic · WiFi uplink (wwan)"');
    expect(html).toContain('aria-label="Clients"');
    expect(html).toContain('aria-label="Uptime"');
    expect(html).toContain('aria-live="polite"');
    expect(html).toContain('>Down</span>');
    expect(html).toContain('>Up</span>');
    // 2048 and 1024 bytes down, 1024 and 0 up per 600 s bucket, as average bit rates.
    expect(html).toContain(
      'Down: min 14 bit/s, max 27 bit/s, last 14 bit/s; Up: min 0 bit/s, max 14 bit/s, last 0 bit/s Use left and right arrow keys to inspect values.',
    );
    expect(html).toContain('Clients: min 2, max 5, last 5');
    expect(html).toContain('Uptime: min 1m, max 2h, last 1m');
    expect(html).toContain('Restarts seen: 1');
    expect(html).not.toContain('Reset history');
  });

  it('empty and degraded: says so and offers the reset', () => {
    seedQuery(getGetStatsHistoryQueryKey({ hours: 24 }), body({ persistence: 'degraded' }));
    const html = render(StatsHistoryCard).body;
    expect(html).toContain('No history yet. The first point appears within 10 minutes.');
    expect(html).toContain('History is not being saved');
    expect(html).toContain('Reset history');
    expect(html).not.toContain('aria-roledescription="chart"');
  });
});
