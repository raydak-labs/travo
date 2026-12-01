# 0038 uPlot for the history and daily usage charts

Status: accepted; amends [0004](0004-frontend-stack.md) ("own SVG charts", "one chunk per route"); chunk naming and CSS placement changed by [0042](0042-sveltekit-hash-router.md)

## Context

The Dashboard history card and the Internet data usage card drew hand-written SVG sparklines
(#232): a line with no time axis, no value axis, no gridlines and no readout (#293). Real
charts need tick selection on a time scale, value ticks with units, hover hit-testing, and a
keyboard readout. Growing the SVG would re-implement a chart library; `docs/web-ui.md` prefers
an established library when the ADRs allow it. Size limits no longer block a library
([0036](0036-no-ui-size-limits.md)).

## Decision

- **Library:** [uPlot](https://github.com/leeoniya/uPlot) `1.6.32`, pinned in
  `web/package.json` `devDependencies` like every bundled package. MIT, no runtime or peer
  dependencies, canvas rendering (one canvas per chart, so a 1008-point 7 day series adds no
  DOM nodes), no animation, ships ESM, CSS and TypeScript types.
- **No wrapper package:** `web/src/lib/ui/TimeSeriesChart.svelte` owns the instance in a
  Svelte 5 `$effect` (create, `ResizeObserver` → `setSize`, `destroy()` on teardown). Browser
  globals stay inside effects and handlers, so the component still renders on the server in
  Vitest. Data shaping, tick and readout formatting, keyboard stepping and theme colours are
  pure functions in `web/src/lib/chart.ts`.
- **Lazy shared chunk:** `uplot` is loaded only through `loadUPlot()` in
  `web/src/lib/ui/uplot-loader.ts` (dynamic `import('uplot')`, cached, retried after a failed
  load). The bundler emits `uPlot.esm-*.js` as its own chunk, requested only when Dashboard or
  Internet mounts a chart; other routes never download it. This is the one exception to one
  chunk per route ([0004](0004-frontend-stack.md)). `uplot/dist/uPlot.min.css` merges into the
  single shell CSS (`cssCodeSplit: false`). While the chunk loads the chart is `aria-busy`; a
  failed load shows the error with Retry in place of the plot.
- **Charts:** time axis with hour ticks (`HH:MM`) for 24 h and day ticks (`Nov 18`) for 7 d
  and daily usage, a zero-based value axis with units (`bit/s` for history traffic as the
  average rate per bucket, bytes per day for usage), gridlines, Down and Up per uplink. A
  missing bucket, a step longer than 1.5 buckets (clock jump, [0026](0026-stats-history.md)) or
  a day without records breaks the line; a lone value is drawn as a point. Daily usage keys are
  calendar days on UTC midnight and are formatted in UTC, so a browser west of UTC never
  shifts a day. Drag-zoom and uPlot's legend are off; touch scrolling works as usual.
- **Theme:** colours come from the semantic tokens in `web/src/app.css` (`--text-muted`,
  `--border`, `--accent`, `--ok`, `--info`, `--warn`). A `MutationObserver` on `data-theme`
  rebuilds the plot when the theme changes.
- **Access:** the plot is a focusable `role="group"` with `aria-roledescription="chart"`, its
  name and a static summary (min, max, last per series, plus the keyboard hint). Hover and
  keyboard (Left, Right, Home, End, Escape) drive one `aria-live="polite"` readout bar above
  the plot with the exact time and every series value. No hidden data table: 1008 rows on a
  7 day chart would bloat the DOM.

## Rejected

- shadcn-svelte chart (layerchart): 74 KB gzip measured in #232, SVG nodes per point.
- Chart.js: about three times uPlot's size, animated by default.
- A Svelte wrapper package for uPlot: an extra dependency for about 40 lines of lifecycle code.
- Growing the hand-written SVG sparkline.

## Consequences

Size report after the change (`pnpm -C web build`, `web/scripts/size-report.mjs`, gzip level 9),
against `main` before it (`de3eda67`):

| | Before | After |
|---|---|---|
| shell | 102.54 KB | 103.15 KB |
| `uPlot.esm-*.js` (lazy) | n/a | 21.33 KB |
| `Dashboard-*.js` | 16.59 KB | 16.79 KB |
| `Internet-*.js` | 11.40 KB | 11.54 KB |
| shared chunk with `TimeSeriesChart` and `chart.ts` (Dashboard and Internet) | 1.27 KB | 4.06 KB |
| total | 304.61 KB | 328.57 KB |

- A route without charts never requests the uPlot JavaScript chunk; the shell grows by
  0.61 KB, mostly uPlot's CSS merged into the one stylesheet. The first Dashboard or Internet visit
  loads the uPlot chunk (21.33 KB), once; the browser caches it.
- Browser checks: `pnpm -C web build && scripts/with-daemon-ui.sh -- node web/scripts/e2e-charts.mjs`
  (`docs/testing.md`).
