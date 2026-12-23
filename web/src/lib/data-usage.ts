import type {
  DataUsageEvent,
  DataUsageView,
  StatsHistoryDay,
  StatsHistoryUplinkBytes,
} from './api/gen';
import type { ChartWindow } from './chart';
import { formatBytes } from './format';
import { m } from './paraglide/messages.js';
import type { StatusKind } from './ui/status';

const DAY = 86400;
const GIB = 1024 ** 3;

export type UplinkTotal = {
  name: StatsHistoryUplinkBytes['name'];
  rx: number;
  tx: number;
  total: number;
};

/** Rows for a period table, both directions summed. */
export function uplinkTotals(uplinks: readonly StatsHistoryUplinkBytes[]): UplinkTotal[] {
  return uplinks.map((u) => ({
    name: u.name,
    rx: u.rx_bytes,
    tx: u.tx_bytes,
    total: u.rx_bytes + u.tx_bytes,
  }));
}

/** Unix seconds of a day key (YYYY-MM-DD) read as UTC midnight: a calendar position for the chart. */
export function dayStart(date: string): number {
  return Date.parse(`${date}T00:00:00Z`) / 1000;
}

/** A period as people say it, "5 Nov – 4 Dec": `end` is the first day after it. */
export function usagePeriod(start: string, end: string): string {
  const day = (seconds: number) =>
    new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(
      seconds * 1000,
    );
  const last = dayStart(end) - DAY;
  return last <= dayStart(start) ? day(dayStart(start)) : `${day(dayStart(start))} – ${day(last)}`;
}

export type DailyTraffic = {
  /** Day starts (UTC midnight of each day key), first to last retained day without holes. */
  timestamps: number[];
  rx: (number | null)[];
  tx: (number | null)[];
};

/**
 * Down and Up bytes per day for an uplink. A day the store has but this uplink is absent
 * from is 0; a day the store lacks (nothing recorded) is null, so the gap stays visible.
 */
export function dailyTraffic(days: readonly StatsHistoryDay[], name: string): DailyTraffic {
  const out: DailyTraffic = { timestamps: [], rx: [], tx: [] };
  const first = days[0];
  const last = days.at(-1);
  if (!first || !last) return out;
  const byDate = new Map(days.map((d) => [d.date, d]));
  for (let at = dayStart(first.date); at <= dayStart(last.date); at += DAY) {
    const date = new Date(at * 1000).toISOString().slice(0, 10);
    const day = byDate.get(date);
    const bytes = day?.uplinks.find((u) => u.name === name);
    out.timestamps.push(at);
    out.rx.push(day ? (bytes?.rx_bytes ?? 0) : null);
    out.tx.push(day ? (bytes?.tx_bytes ?? 0) : null);
  }
  return out;
}

/** The chart window over the retained days; undefined without days. */
export function dayFrame(days: readonly StatsHistoryDay[]): ChartWindow | undefined {
  const first = days[0];
  const last = days.at(-1);
  if (!first || !last) return undefined;
  return { start: dayStart(first.date), end: dayStart(last.date), intervalSeconds: DAY };
}

/** Uplinks with traffic on any retained day, in API order. */
export function dayUplinks(days: readonly StatsHistoryDay[]): StatsHistoryUplinkBytes['name'][] {
  const names: StatsHistoryUplinkBytes['name'][] = [];
  for (const d of days) {
    for (const u of d.uplinks) if (!names.includes(u.name)) names.push(u.name);
  }
  return names;
}

/** Used share of the limit in whole percent, capped for display at 999. */
export function usedPercent(used: number, limit: number): number {
  if (limit <= 0) return 0;
  return Math.min(999, Math.floor((used * 100) / limit));
}

/** The limit field works in GiB; the API in bytes. */
export function gibToBytes(gib: number): number {
  return Math.round(gib * GIB);
}

export function bytesToGib(bytes: number): number {
  return Math.round((bytes / GIB) * 100) / 100;
}

/** Newest first, at most `limit` entries. */
export function recentEvents(events: readonly DataUsageEvent[], limit = 20): DataUsageEvent[] {
  return [...events].reverse().slice(0, limit);
}

export function budgetText(v: DataUsageView): string {
  return m.usage_budget_used({
    used: formatBytes(v.budget_used_bytes),
    limit: formatBytes(v.budget.limit_bytes),
    percent: usedPercent(v.budget_used_bytes, v.budget.limit_bytes),
  });
}

/** Data usage in one line: the problem if there is one, else the budget, else the period's total. */
export function usageSummary(v: DataUsageView): { text: string; kind?: StatusKind } {
  if (v.budget_state === 'unreadable') return { text: m.usage_budget_unreadable(), kind: 'warn' };
  if (v.budget_state === 'exceeded') return { text: budgetText(v), kind: 'danger' };
  if (v.budget_state === 'warning') return { text: budgetText(v), kind: 'warn' };
  if (v.persistence === 'degraded') return { text: m.history_not_saved(), kind: 'warn' };
  if (v.budget_state === 'ok') return { text: budgetText(v) };
  const total = uplinkTotals(v.billing_period.uplinks).reduce((sum, u) => sum + u.total, 0);
  return { text: m.usage_total({ total: formatBytes(total) }) };
}
