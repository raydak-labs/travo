/**
 * Fills a form once per load cycle and refills after `refill()` once the next fresh query
 * value settles (`apiQuery` disables structural sharing, so a reload always yields a new
 * reference even when the server data is equal).
 */
export function formFrom<T>(
  source: { readonly data: T | undefined } | (() => T | undefined),
  fill: (data: T) => void,
): { refill: () => void; keep: () => void } {
  const read = typeof source === 'function' ? source : () => source.data;
  let filled = false;
  let lastSeen: T | undefined;
  const initial = read();
  if (initial !== undefined) {
    filled = true;
    lastSeen = initial;
    fill(initial);
  }
  $effect(() => {
    const data = read();
    if (data === undefined) return;
    if (!filled && data !== lastSeen) {
      filled = true;
      lastSeen = data;
      fill(data);
    }
  });
  return {
    refill() {
      filled = false;
    },
    /** Drops a refill that never got its value: what is in the form now is newer. */
    keep() {
      filled = true;
    },
  };
}
