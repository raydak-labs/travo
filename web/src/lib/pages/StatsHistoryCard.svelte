<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as ToggleGroup from '#lib/components/ui/toggle-group';
import { getStatsHistoryQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { clearStatsHistory, fetchStatsHistory, type HistoryRange } from '../api/stats-history';
import type { ChartSeries, ChartTimeAxis } from '../chart';
import { formatBitRate, formatBytes, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { historyView, summarize } from '../stats-history';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import TimeSeriesChart from '../ui/TimeSeriesChart.svelte';

const ranges: { hours: HistoryRange; label: () => string }[] = [
  { hours: 24, label: m.history_range_day },
  { hours: 168, label: m.history_range_week },
];

let hours = $state<HistoryRange>(24);
const rangeItemClass =
  'data-[state=on]:bg-primary data-[state=on]:text-primary-foreground data-[state=on]:hover:bg-primary/90 data-[state=on]:hover:text-primary-foreground';

// One-off load per range: points are 10 min buckets, a poll would add nothing.
const history = apiQuery(
  () => getStatsHistoryQueryKey({ query: { hours } }),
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
      void invalidate(getStatsHistoryQueryKey({ query: { hours } }));
    } else {
      notify.error(m.history_reset_failed());
    }
  } finally {
    resetting = false;
  }
}
</script>

<Section title={m.history_title()}>
  <div class="flex flex-col gap-4">
    <ToggleGroup.Root
      type="single"
      variant="outline"
      size="sm"
      spacing={2}
      aria-label={m.history_range_label()}
      bind:value={
        () => String(hours),
        (next) => {
          if (next) pick(Number(next) as HistoryRange);
        }
      }
    >
      {#each ranges as range (range.hours)}
        <ToggleGroup.Item value={String(range.hours)} class={rangeItemClass}>{range.label()}</ToggleGroup.Item>
      {/each}
    </ToggleGroup.Root>
    <LoadState {...loadView(history)}>
      {#if history.data && view}
        {#if history.data.persistence === 'degraded'}
          <div class="flex flex-wrap items-center gap-2">
            <Status kind="warn">{m.history_not_saved()}</Status>
            <span class="text-sm text-muted-foreground">{m.history_degraded()}</span>
            <Button variant="outline" size="sm" type="button" disabled={resetting} onclick={reset}>
              {m.history_reset()}
            </Button>
          </div>
        {/if}
        {#if history.data.points.length === 0}
          <p class="text-muted-foreground">{m.history_empty({ minutes })}</p>
        {:else}
          <dl class="grid gap-4">
            {#each view.traffic as uplink (uplink.name)}
              {@const title = m.history_traffic({ uplink: uplink.name })}
              <div>
                <dt class="flex justify-between gap-2 text-sm">
                  <span>{title}</span>
                  <span class="text-muted-foreground tabular-nums">
                    {m.history_traffic_total({ bytes: formatBytes(uplink.total) })}
                  </span>
                </dt>
                <dd>
                  <TimeSeriesChart
                    timestamps={view.timestamps}
                    series={trafficSeries(uplink.rxBitsPerSec, uplink.txBitsPerSec)}
                    window={frame}
                    unit="bit_rate"
                    {timeAxis}
                    label={title}
                    summary={[
                      describe(m.chart_down(), uplink.rxBitsPerSec, formatBitRate),
                      describe(m.chart_up(), uplink.txBitsPerSec, formatBitRate),
                    ].join('; ')}
                  />
                </dd>
              </div>
            {/each}
            <div>
              <dt class="text-sm">{m.history_clients()}</dt>
              <dd>
                <TimeSeriesChart
                  timestamps={view.timestamps}
                  series={[{ id: 'clients', label: m.history_clients(), tone: 'accent', values: view.clients }]}
                  window={frame}
                  unit="count"
                  {timeAxis}
                  label={m.history_clients()}
                  summary={describe(m.history_clients(), view.clients, String)}
                />
              </dd>
            </div>
            <div>
              <dt class="flex justify-between gap-2 text-sm">
                <span>{m.history_uptime()}</span>
                <span class="text-muted-foreground">{m.history_reboots({ count: view.reboots })}</span>
              </dt>
              <dd>
                <TimeSeriesChart
                  timestamps={view.timestamps}
                  series={[{ id: 'uptime', label: m.history_uptime(), tone: 'info', values: view.uptime }]}
                  window={frame}
                  unit="uptime"
                  {timeAxis}
                  label={m.history_uptime()}
                  summary={describe(m.history_uptime(), view.uptime, formatUptime)}
                />
              </dd>
            </div>
          </dl>
        {/if}
      {/if}
    </LoadState>
  </div>
</Section>
<ConfirmDialog {confirm} />
