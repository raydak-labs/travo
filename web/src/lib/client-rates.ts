import type { ClientList, LanClient } from './api/clients';

/** Bits per second, from the client's side. */
export type ClientRate = { down: number; up: number };
export type ClientRates = Record<string, ClientRate>;
type Sample = { clients: LanClient[]; at: number };

// Closer reads (a refetch after an edit) are too noisy, older ones no longer say "now".
const MIN_MS = 3_000;
const MAX_MS = 30_000;

/**
 * Rates between two reads of the AP counters, by MAC. A device that joined another AP or whose
 * counter started over has none until the next read.
 */
export function clientRates(before: Sample, now: Sample): ClientRates {
  const seconds = (now.at - before.at) / 1000;
  const rates: ClientRates = {};
  if (seconds <= 0) return rates;
  for (const c of now.clients) {
    const old = before.clients.find((o) => o.mac === c.mac && o.ap === c.ap);
    if (c.down_bytes === undefined || c.up_bytes === undefined) continue;
    if (old?.down_bytes === undefined || old.up_bytes === undefined) continue;
    const down = c.down_bytes - old.down_bytes;
    const up = c.up_bytes - old.up_bytes;
    if (down < 0 || up < 0) continue;
    rates[c.mac] = { down: (down * 8) / seconds, up: (up * 8) / seconds };
  }
  return rates;
}

/** Adds the rates since the previous read to each client list; `at` is a monotonic time in ms. */
export function createRateTracker() {
  let last: Sample | undefined;
  let rates: ClientRates = {};
  return (list: ClientList, at: number): ClientList & { rates: ClientRates } => {
    const age = last ? at - last.at : Number.POSITIVE_INFINITY;
    if (last && age < MIN_MS) return { ...list, rates };
    const now = { clients: list.clients, at };
    rates = last && age <= MAX_MS ? clientRates(last, now) : {};
    last = now;
    return { ...list, rates };
  };
}
