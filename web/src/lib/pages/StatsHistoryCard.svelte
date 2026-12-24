<script lang="ts">
import { MediaQuery } from 'svelte/reactivity';
import Button from '#lib/components/ui/button/button.svelte';
import { getGetStatsHistoryQueryKey } from '../api/gen';
import { clearStatsHistory, fetchStatsHistory, type HistoryRange } from '../api/stats-history';
import type { ChartSeries, ChartTimeAxis, ChartUnit } from '../chart';
import { formatBitRate, formatBytes, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { historyView, summarize } from '../stats-history';
import { uplinkLabel } from '../topology-labels';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import RangeToggle from '../ui/RangeToggle.svelte';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';
import TimeSeriesChart from '../ui/TimeSeriesChart.svelte';

const ranges: { hours: HistoryRange; label: () => string }[] = [
  { hours: 24, label: m.history_range_day },
  { hours: 168, label: m.history_range_week },
];

let hours = $state<HistoryRange>(24);

// One-off load per range: points are 10 min buckets, a poll would add nothing.
const history = apiQuery(
  () => getGetStatsHistoryQueryKey({ hours }),
  (signal) => fetchStatsHistory(hours, signal),
);
const confirm = createConfirm();
let resetting = $state(false);

const view = $derived(
  history.data ? historyView(history.data.points, history.data.interval_seconds) : undefined,
);
// The router clock frames the window, so a skewed browser clock cannot shift the line.
const frame = $derived.by(() => {
  const end = history.data?.points.at(-1)?.at ?? 0;
  return { start: end - hours * 3600, end, intervalSeconds: history.data?.interval_seconds ?? 600 };
});
const minutes = $derived(Math.round((history.data?.interval_seconds ?? 600) / 60));
const timeAxis = $derived<ChartTimeAxis>(hours === 24 ? 'hours' : 'days');

function pick(next: HistoryRange) {
  if (next === hours) return;
  hours = next;
}

function describe(
  title: string,
  values: readonly (number | null)[],
  format: (n: number) => string,
) {
  const s = summarize(values);
  if (!s) return `${title}: ${m.history_no_values()}`;
  return m.history_summary({
    title,
    min: format(s.min),
    max: format(s.max),
    last: format(s.last),
  });
}

function trafficSeries(rx: (number | null)[], tx: (number | null)[]): ChartSeries[] {
  return [
    { id: 'rx', label: m.chart_down(), tone: 'accent', values: rx },
    { id: 'tx', label: m.chart_up(), tone: 'ok', values: tx },
  ];
}

type Chart = {
  id: string;
  title: string;
  note?: string;
  unit: ChartUnit;
  series: ChartSeries[];
  summary: string;
};

const charts = $derived.by((): Chart[] => {
  if (!view) return [];
  const traffic = view.traffic.map((uplink): Chart => {
    return {
      id: `traffic-${uplink.name}`,
      title: m.history_traffic({ uplink: uplinkLabel(uplink.name) }),
      note: m.history_traffic_total({ bytes: formatBytes(uplink.total) }),
      unit: 'bit_rate',
      series: trafficSeries(uplink.rxBitsPerSec, uplink.txBitsPerSec),
      summary: [
        describe(m.chart_down(), uplink.rxBitsPerSec, formatBitRate),
        describe(m.chart_up(), uplink.txBitsPerSec, formatBitRate),
      ].join('; '),
    };
  });
  return [
    ...traffic,
    {
      id: 'clients',
      title: m.history_clients(),
      unit: 'count',
      series: [{ id: 'clients', label: m.history_clients(), tone: 'accent', values: view.clients }],
      summary: describe(m.history_clients(), view.clients, String),
    },
    {
      id: 'uptime',
      title: m.history_uptime(),
      note: m.history_reboots({ count: view.reboots }),
      unit: 'uptime',
      series: [{ id: 'uptime', label: m.history_uptime(), tone: 'info', values: view.uptime }],
      summary: describe(m.history_uptime(), view.uptime, formatUptime),
    },
  ];
});
const narrow = new MediaQuery('max-width: 767.98px', false);
let metric = $state('');
const shown = $derived(charts.find((c) => c.id === metric) ?? charts[0]);

async function reset() {
  const ok = await confirm.ask({
    title: m.history_reset_title(),
    description: m.history_reset_body(),
    action: m.history_reset(),
    tone: 'danger',
  });
  if (!ok || resetting) return;
  resetting = true;
  try {
    if (await clearStatsHistory()) {
      notify.success(m.history_reset_done());
      void invalidate(getGetStatsHistoryQueryKey({ hours }));
    } else {
      notify.error(m.history_reset_failed());
    }
  } finally {
    resetting = false;
  }
}
</script>

{#snippet plot(chart: Chart, titled: boolean, wide = false)}
  <div class={wide ? '@4xl/page:col-span-2' : ''}>
    <dt class="flex justify-between gap-2 text-sm">
      <span class={titled ? 'font-medium' : 'sr-only'}>{chart.title}</span>
      {#if chart.note}<span class="text-muted-foreground tabular-nums">{chart.note}</span>{/if}
    </dt>
    <dd>
      <TimeSeriesChart timestamps={view?.timestamps ?? []} series={chart.series} window={frame} unit={chart.unit}
        {timeAxis} label={chart.title} summary={chart.summary} />
    </dd>
  </div>
{/snippet}

<Section title={m.history_title()}>
  {#snippet actions()}
    <RangeToggle label={m.history_range_label()} options={ranges.map((r) => ({ value: String(r.hours), label: r.label() }))}
      bind:value={() => String(hours), (next) => pick(Number(next) as HistoryRange)} />
  {/snippet}
  <div class="flex flex-col gap-4">
    <LoadState {...loadView(history)}>
      {#if history.data && view}
        {#if history.data.persistence === 'degraded'}
          <Notice tone="warn" role="status" class="py-2">
            <span class="font-medium">{m.history_not_saved()}.</span> {m.history_degraded()}
            {#snippet actions()}
              <Button variant="outline" size="sm" type="button" disabled={resetting} onclick={reset}>
                {m.history_reset()}
              </Button>
            {/snippet}
          </Notice>
        {/if}
        {#if history.data.points.length === 0}
          <p class="text-muted-foreground">{m.history_empty({ minutes })}</p>
        {:else}
          {#if narrow.current}
            <!-- Phones show one chart at a time: four in a row would be most of the page. -->
            <SelectField aria-label={m.history_metric()} class="w-full" bind:value={() => shown?.id ?? '', (id) => { metric = id; }}
              options={charts.map((c) => ({ value: c.id, label: c.title }))} />
            {#if shown}<dl>{@render plot(shown, false)}</dl>{/if}
          {:else}
            <dl class="grid gap-x-8 gap-y-6 @4xl/page:grid-cols-2">
              {#each charts as chart, i (chart.id)}{@render plot(chart, true, i === charts.length - 1 && i % 2 === 0)}{/each}
            </dl>
          {/if}
        {/if}
      {/if}
    </LoadState>
  </div>
</Section>
<ConfirmDialog {confirm} />
