<script lang="ts">
import 'uplot/dist/uPlot.min.css';
import { untrack } from 'svelte';
import type uPlot from 'uplot';
import Button from '#lib/components/ui/button/button.svelte';
import {
  alignTimeSeries,
  axisTickLabels,
  type ChartSeries,
  type ChartSeriesTone,
  type ChartTimeAxis,
  type ChartUnit,
  type ChartWindow,
  chartXRange,
  formatChartValue,
  formatTimeTick,
  isolatedIndices,
  readoutAt,
  resolveChartColors,
  stepIndex,
  valueAxisIncrs,
} from '../chart';
import { m } from '../paraglide/messages.js';
import Notice from './Notice.svelte';
import { loadUPlot } from './uplot-loader';

// uPlot is driven directly (ADR 0038): no wrapper package. Browser globals stay inside effects
// and handlers, so the component also renders on the server (tests) without a DOM.
let {
  timestamps,
  series,
  window: frame,
  unit,
  timeAxis,
  utc = false,
  label,
  summary,
  height = 176,
}: {
  timestamps: readonly number[];
  series: readonly ChartSeries[];
  window: ChartWindow;
  unit: ChartUnit;
  timeAxis: ChartTimeAxis;
  /** Timestamps are calendar days stored as UTC midnight: ticks and readout ignore the browser zone. */
  utc?: boolean;
  /** Accessible chart name. */
  label: string;
  /** Static accessible summary, e.g. min, max and last per series. */
  summary: string;
  /** Plot height in CSS pixels. */
  height?: number;
} = $props();

const X_INCRS: Record<ChartTimeAxis, number[]> = {
  hours: [3600, 7200, 10800, 14400, 21600, 43200],
  days: [86400, 172800, 604800, 1209600, 2592000],
};
const SWATCH: Record<ChartSeriesTone, string> = {
  accent: 'bg-primary',
  ok: 'bg-ok',
  info: 'bg-info',
  warn: 'bg-warn',
};
const HIDDEN = { left: -10, top: -10 };

const summaryId = $props.id();
let host = $state<HTMLDivElement>();
let plot: uPlot | undefined;
let activeIndex = $state<number | null>(null);
let loading = $state(true);
let loadError = $state<string | null>(null);
let attempt = $state(0);
let theme = $state(0);

// A lone series needs no legend: its newest sample says more, also when it is missing.
const latest = $derived.by(() => {
  if (series.length !== 1) return undefined;
  const value = series[0]?.values.at(-1);
  return value === undefined ? undefined : formatChartValue(value, unit, m.chart_missing());
});
const aligned = $derived(alignTimeSeries(timestamps, series, frame.intervalSeconds));
const readout = $derived(
  activeIndex === null
    ? null
    : readoutAt(timestamps, series, activeIndex, unit, timeAxis, m.chart_missing(), utc),
);

// The theme toggle swaps data-theme on <html>; canvas colours are read once per build.
$effect(() => {
  const observer = new MutationObserver(() => theme++);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  return () => observer.disconnect();
});

$effect(() => {
  const el = host;
  if (!el) return;
  void theme;
  void attempt;
  const opts = options(resolveChartColors(getComputedStyle(document.documentElement)));
  const data: uPlot.AlignedData = [aligned.timestamps, ...aligned.series];
  let cancelled = false;
  let resize: ResizeObserver | undefined;
  loading = true;
  loadError = null;
  loadUPlot().then(
    (UPlot) => {
      if (cancelled) return;
      plot = new UPlot({ ...opts, width: el.clientWidth }, data, el);
      resize = new ResizeObserver(([entry]) => {
        const width = Math.floor(entry?.contentRect.width ?? 0);
        if (width > 0) plot?.setSize({ width, height });
      });
      resize.observe(el);
      loading = false;
    },
    (error: unknown) => {
      if (cancelled) return;
      loadError = error instanceof Error ? error.message : String(error);
      loading = false;
    },
  );
  return () => {
    cancelled = true;
    resize?.disconnect();
    plot?.destroy();
    plot = undefined;
  };
});

function options(palette: ReturnType<typeof resolveChartColors>): Omit<uPlot.Options, 'width'> {
  const axis = {
    stroke: palette.textMuted,
    grid: { stroke: palette.border, width: 1 },
    ticks: { stroke: palette.border, width: 1 },
  };
  const realIndex = aligned.realIndexByAligned;
  return {
    height,
    legend: { show: false },
    cursor: { drag: { x: false, y: false, setScale: false } },
    scales: {
      // Day keys sit on UTC midnight: numeric splits keep them there in every browser zone.
      x: { time: !utc, range: () => chartXRange(frame) },
      y: { auto: true, range: (_u, _min, max) => [0, max > 0 ? max * 1.1 : 1] },
    },
    axes: [
      {
        ...axis,
        side: 2,
        size: 28,
        grid: { show: false },
        incrs: X_INCRS[timeAxis],
        values: (_u, splits) => splits.map((s) => formatTimeTick(s, timeAxis, utc)),
      },
      {
        ...axis,
        side: 3,
        incrs: valueAxisIncrs(unit),
        values: (_u, splits) => axisTickLabels(splits, unit),
        // Wide enough for "0.5 Mbit/s"; on phones only as wide as its labels. With room to spare the
        // width is fixed, so charts above each other start on one line.
        size: (u, values) =>
          u.width >= 420
            ? 88
            : Math.max(
                44,
                Math.min(96, Math.max(0, ...(values ?? []).map((v) => v.length)) * 7) + 18,
              ),
      },
    ],
    series: [
      {},
      ...series.map((s, i) => {
        const color = palette.series[s.tone];
        const lone = isolatedIndices(aligned.series[i] ?? []);
        return {
          label: s.label,
          stroke: color,
          width: 2,
          // The first series carries the card, so it alone gets a faint area.
          ...(i === 0 ? { fill: `color-mix(in srgb, ${color} 12%, transparent)` } : {}),
          spanGaps: false,
          // A value without a recorded neighbour has no line to sit on: draw it as a point.
          points: {
            show: false,
            size: 5,
            fill: color,
            stroke: color,
            filter: lone.length > 0 ? lone : null,
          },
        };
      }),
    ],
    hooks: {
      // uPlot sets its scales in a microtask after construction and moves the cursor to "none"
      // on that first draw; a point selected meanwhile (focus while loading, a theme rebuild)
      // is restored once the scales exist.
      ready: [
        (u) =>
          moveCursor(
            u,
            untrack(() => activeIndex),
          ),
      ],
      setCursor: [
        (u) => {
          if (u.status !== 1) return;
          const idx = u.cursor.idx;
          activeIndex = idx == null ? null : (realIndex[idx] ?? null);
        },
      ],
    },
  };
}

/** Moves the crosshair to a point of the caller's data, or hides it; a no-op until the plot is ready. */
function showCursor(index: number | null) {
  if (plot?.status === 1) moveCursor(plot, index);
}

function moveCursor(u: uPlot, index: number | null) {
  const at = index === null ? undefined : timestamps[index];
  u.setCursor(at === undefined ? HIDDEN : { left: u.valToPos(at, 'x'), top: -1 }, false);
}

function onfocus() {
  if (timestamps.length === 0) return;
  activeIndex = timestamps.length - 1;
  showCursor(activeIndex);
}

function onkeydown(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End', 'Escape'].includes(event.key)) return;
  event.preventDefault();
  activeIndex = stepIndex(activeIndex, timestamps.length, event.key);
  showCursor(activeIndex);
}

function onblur() {
  activeIndex = null;
  showCursor(null);
}

function retry() {
  attempt++;
}
</script>

<div class="flex flex-col gap-2">
  <div class="flex min-h-6 flex-wrap items-center gap-x-3 gap-y-1 text-sm" aria-live="polite" aria-atomic="true">
    {#if readout}
      <span class="text-foreground tabular-nums">{readout.timeLabel}</span>
      {#each readout.entries as entry (entry.id)}
        <span class="inline-flex items-center gap-1.5 text-muted-foreground">
          <span aria-hidden="true" class="size-2.5 shrink-0 rounded-sm {SWATCH[entry.tone]}"></span>
          <span>{entry.label}: <span class="text-foreground tabular-nums">{entry.formatted}</span></span>
        </span>
      {/each}
    {:else if series.length > 1}
      {#each series as s (s.id)}
        <span class="inline-flex items-center gap-1.5 text-muted-foreground">
          <span aria-hidden="true" class="size-2.5 shrink-0 rounded-sm {SWATCH[s.tone]}"></span>
          <span>{s.label}</span>
        </span>
      {/each}
    {:else if latest}
      <span class="text-muted-foreground">{m.chart_latest({ value: latest })}</span>
    {/if}
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    role="group"
    aria-roledescription={m.chart_role()}
    aria-label={label}
    aria-describedby={summaryId}
    aria-busy={loading ? 'true' : undefined}
    tabindex="0"
    class="time-series-chart rounded-sm"
    {onfocus}
    {onkeydown}
    {onblur}
  >
    <!-- Inline-size containment: the canvas never widens the card, so the plot can shrink with it. -->
    <div bind:this={host} class="[contain:inline-size]" style:height="{height}px"></div>
  </div>
  {#if loadError !== null}
    <Notice tone="danger">
      {m.chart_load_error({ cause: loadError })}
      {#snippet actions()}<Button variant="outline" size="sm" type="button" onclick={retry}>{m.load_retry()}</Button>{/snippet}
    </Notice>
  {/if}
  <p id={summaryId} class="sr-only">{summary} {m.chart_keyboard_hint()}</p>
</div>
