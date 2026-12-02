import { describe, expect, it } from 'vitest';
import { HISTORY_END, historyBody, usageBody } from './chart-stubs.mjs';

describe('chart-stubs', () => {
  it('builds history buckets with a clock gap, restart, uplink switch and degraded status', () => {
    const day = historyBody(24);
    expect(day.interval_seconds).toBe(600);
    expect(day.persistence).toBe('degraded');
    expect(day.points).toHaveLength(24 * 6 - 3);
    expect(day.points.at(-1)?.at).toBe(HISTORY_END);
    expect(day.points.some((p) => p.uplinks.length === 0)).toBe(true);
    expect(day.points.some((p) => p.up.includes('wwan'))).toBe(true);
    expect(day.points.some((p) => p.up.includes('usbtether'))).toBe(true);
  });

  it('builds usage days with a missing day and consistent billing period totals', () => {
    const usage = usageBody();
    expect(usage.days.map((d) => d.date)).not.toContain('2026-11-10');
    const wwanTotal = usage.days.reduce(
      (sum, day) => sum + (day.uplinks.find((u) => u.name === 'wwan')?.rx_bytes ?? 0),
      0,
    );
    expect(usage.billing_period.uplinks.find((u) => u.name === 'wwan')?.rx_bytes).toBe(wwanTotal);
  });
});
