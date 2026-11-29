import type { StatsHistoryPoint, StatsHistoryUplinkBytes } from './api/gen';

export type Uplink = StatsHistoryUplinkBytes['name'];

/** Bucket length the daemon uses (ADR 0026); used when a response carries none. */
const DEFAULT_INTERVAL_SECONDS = 600;

export type HistoryView = {
  /** Bucket ends (`at`, unix seconds), one per point; every series below is aligned to it. */
  timestamps: number[];
  /**
   * Average Down and Up bit rate per bucket, one entry per uplink seen in the range, in API
   * order; null where the daemon recorded no value. `total` is rx+tx bytes over the range.
   */
  traffic: {
    name: Uplink;
    total: number;
    rxBitsPerSec: (number | null)[];
    txBitsPerSec: (number | null)[];
  }[];
  clients: (number | null)[];
  uptime: (number | null)[];
  /** Uptime went down between two points: the router restarted in between (ADR 0026). */
  reboots: number;
};

export type Summary = { min: number; max: number; last: number };

/** Splits the points into the series the history card draws. */
export function historyView(
  points: readonly StatsHistoryPoint[],
  intervalSeconds = DEFAULT_INTERVAL_SECONDS,
): HistoryView {
  const secs = intervalSeconds > 0 ? intervalSeconds : DEFAULT_INTERVAL_SECONDS;
  const names: Uplink[] = [];
  for (const point of points) {
    for (const uplink of point.uplinks) {
      if (!names.includes(uplink.name)) names.push(uplink.name);
    }
  }
  const traffic = names.map((name) => {
    const bytes = points.map((point) => point.uplinks.find((uplink) => uplink.name === name));
    const rate = (n: number | undefined) => (n === undefined ? null : (n * 8) / secs);
    return {
      name,
      total: bytes.reduce((sum, b) => sum + (b ? b.rx_bytes + b.tx_bytes : 0), 0),
      rxBitsPerSec: bytes.map((b) => rate(b?.rx_bytes)),
      txBitsPerSec: bytes.map((b) => rate(b?.tx_bytes)),
    };
  });
  let reboots = 0;
  points.reduce<StatsHistoryPoint | undefined>((previous, point) => {
    if (previous && point.uptime_seconds < previous.uptime_seconds) reboots++;
    return point;
  }, undefined);
  return {
    timestamps: points.map((point) => point.at),
    traffic,
    clients: points.map((point) => point.clients),
    uptime: points.map((point) => point.uptime_seconds),
    reboots,
  };
}

/** Min, max and last of the recorded values; null when there are none. */
export function summarize(values: readonly (number | null)[]): Summary | null {
  const recorded = values.filter((v): v is number => v !== null);
  const last = recorded.at(-1);
  if (last === undefined) return null;
  return { min: Math.min(...recorded), max: Math.max(...recorded), last };
}
