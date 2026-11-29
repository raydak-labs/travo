// Page scripts that stub the stats history and data usage responses for browser checks and
// screenshots (`e2e-charts.mjs`, `screenshots.mjs`). Shapes follow the generated API types
// (`StatsHistoryBody`, `DataUsageView` in src/lib/api/gen/types.gen.ts); they model API states,
// not router captures, so no router is involved.

/** Newest history bucket end: 2026-11-18 12:00 UTC. */
export const HISTORY_END = Date.UTC(2026, 10, 18, 12) / 1000;
const BUCKET = 600;

/**
 * `GET /api/v1/stats/history?hours=N`: N hours of 10 min buckets ending at HISTORY_END, with a
 * restart (its bucket has no uplink bytes, as the daemon records none across a reboot), a lone
 * bucket after it (drawn as a dot), an uplink switch, a three-bucket clock gap and a degraded
 * history file.
 */
export function historyBody(hours) {
  const n = hours * 6;
  const points = [];
  for (let i = 0; i < n; i++) {
    if (i >= 30 && i < 33) continue;
    const wave = Math.sin(i / 9) + 1;
    const uplink = i < 100 ? 'wwan' : 'usbtether';
    const uplinks =
      i === 60 || i === 62
        ? []
        : [
            {
              name: uplink,
              rx_bytes: Math.round(wave * 40e6 + (i % 7) * 3e6),
              tx_bytes: Math.round(wave * 6e6),
            },
          ];
    points.push({
      at: HISTORY_END - (n - 1 - i) * BUCKET,
      uptime_seconds: i < 60 ? 86400 + i * BUCKET : (i - 60) * BUCKET + 120,
      clients: 2 + Math.round(wave * 3),
      uplinks,
      up: [uplink],
    });
  }
  return { interval_seconds: BUCKET, retention_hours: 168, persistence: 'degraded', points };
}

const GIB = 1024 ** 3;

/**
 * `GET /api/v1/network/usage`: two weeks of day totals with one day missing (no traffic
 * recorded) and a second uplink on a few days.
 */
export function usageBody() {
  const days = [];
  for (let d = 5; d <= 18; d++) {
    if (d === 10) continue;
    const date = `2026-11-${String(d).padStart(2, '0')}`;
    const uplinks = [
      {
        name: 'wwan',
        rx_bytes: Math.round((1 + Math.sin(d)) * 0.6 * GIB),
        tx_bytes: (d % 4) * 40e6,
      },
    ];
    if (d >= 14 && d <= 16)
      uplinks.push({ name: 'usbtether', rx_bytes: d * 20e6, tx_bytes: d * 2e6 });
    days.push({ date, uplinks });
  }
  const sum = (name, key) =>
    days.reduce((s, day) => s + (day.uplinks.find((u) => u.name === name)?.[key] ?? 0), 0);
  return {
    persistence: 'ok',
    budget: {
      enabled: true,
      limit_bytes: 20 * GIB,
      warn_percent: 80,
      start_day: 5,
      uplinks: ['wwan'],
    },
    budget_state: 'ok',
    budget_used_bytes: sum('wwan', 'rx_bytes') + sum('wwan', 'tx_bytes'),
    today: { start: '2026-11-18', end: '2026-11-19', uplinks: days.at(-1).uplinks },
    billing_period: {
      start: '2026-11-05',
      end: '2026-12-05',
      uplinks: ['wwan', 'usbtether'].map((name) => ({
        name,
        rx_bytes: sum(name, 'rx_bytes'),
        tx_bytes: sum(name, 'tx_bytes'),
      })),
    },
    days,
    retention_hours: 168,
    uptime: {
      events: [{ at: HISTORY_END - 3 * 86400, kind: 'boot' }],
      availability: [{ name: 'wwan', up_samples: 980, samples: 1008 }],
    },
  };
}

/** A page script answering both requests from the bodies above; everything else goes through. */
export function chartStubScript() {
  return `(() => {
    const historyBody = ${historyBody.toString()};
    const usageBody = ${usageBody.toString()};
    const HISTORY_END = ${HISTORY_END};
    const BUCKET = ${BUCKET};
    const GIB = ${GIB};
    const real = window.fetch;
    window.fetch = (input, init) => {
      const request = new Request(input, init);
      const url = new URL(request.url);
      if (url.pathname === '/api/v1/stats/history' && request.method === 'GET') {
        return Promise.resolve(Response.json(historyBody(Number(url.searchParams.get('hours') ?? 24))));
      }
      if (url.pathname === '/api/v1/network/usage' && request.method === 'GET') {
        return Promise.resolve(Response.json(usageBody()));
      }
      return real(request);
    };
  })()`;
}
