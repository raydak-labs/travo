import { describe, expect, it } from 'vitest';
import type { StatsHistoryPoint } from './api/gen';
import { historyView, summarize } from './stats-history';

const point = (at: number, uptime: number, extra: Partial<StatsHistoryPoint> = {}) => ({
  at,
  uptime_seconds: uptime,
  clients: 3,
  uplinks: [],
  up: null,
  ...extra,
});

describe('historyView', () => {
  it('splits Down and Up into average bit rates per uplink, keeps missing buckets as null and counts uptime resets', () => {
    const view = historyView(
      [
        point(600, 6000, { uplinks: [{ name: 'wwan', rx_bytes: 100, tx_bytes: 20 }] }),
        point(1200, 6600, {
          clients: null,
          uplinks: [
            { name: 'wwan', rx_bytes: 50, tx_bytes: 5 },
            { name: 'usbtether', rx_bytes: 7, tx_bytes: 1 },
          ],
        }),
        point(1800, 300),
        point(2400, 900, { uplinks: [{ name: 'wwan', rx_bytes: 1, tx_bytes: 0 }] }),
      ],
      100,
    );
    expect(view.timestamps).toEqual([600, 1200, 1800, 2400]);
    expect(view.traffic.map((t) => [t.name, t.total])).toEqual([
      ['wwan', 176],
      ['usbtether', 8],
    ]);
    expect(view.traffic[0]?.rxBitsPerSec).toEqual([8, 4, null, 0.08]);
    expect(view.traffic[0]?.txBitsPerSec).toEqual([1.6, 0.4, null, 0]);
    expect(view.traffic[1]?.rxBitsPerSec).toEqual([null, 0.56, null, null]);
    expect(view.traffic[1]?.txBitsPerSec).toEqual([null, 0.08, null, null]);
    expect(view.clients).toEqual([3, null, 3, 3]);
    expect(view.uptime).toEqual([6000, 6600, 300, 900]);
    expect(view.reboots).toBe(1);
  });

  it('divides by the 10 min bucket when the interval is missing or invalid', () => {
    const points = [point(600, 600, { uplinks: [{ name: 'wan', rx_bytes: 75, tx_bytes: 0 }] })];
    expect(historyView(points).traffic[0]?.rxBitsPerSec).toEqual([1]);
    expect(historyView(points, 0).traffic[0]?.rxBitsPerSec).toEqual([1]);
  });

  it('is empty for no points', () => {
    expect(historyView([])).toEqual({
      timestamps: [],
      traffic: [],
      clients: [],
      uptime: [],
      reboots: 0,
    });
  });
});

describe('summarize', () => {
  it('ignores nulls and reports the last recorded value', () => {
    expect(summarize([4, 9, 2, null])).toEqual({ min: 2, max: 9, last: 2 });
    expect(summarize([null])).toBeNull();
  });
});
