<script lang="ts">
import type { DataUsageView } from '../api/data-usage';
import { dailyTraffic, dayFrame, dayUplinks, recentEvents, usedPercent } from '../data-usage';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { summarize } from '../stats-history';
import { uplinkLabel } from '../topology-labels';
import GroupHeading from '../ui/GroupHeading.svelte';
import InfoTip from '../ui/InfoTip.svelte';
import TimeSeriesChart from '../ui/TimeSeriesChart.svelte';

// Behind "Show details" of the data usage card: the daily charts and the uplink log.
let { view: v }: { view: DataUsageView } = $props();
const frame = $derived(dayFrame(v.days));
const uptimeTitle = $derived(m.usage_uptime_title({ days: Math.round(v.retention_hours / 24) }));

function describe(title: string, values: readonly (number | null)[]): string {
  const s = summarize(values);
  if (!s) return `${title}: ${m.history_no_values()}`;
  return m.history_summary({
    title,
    min: formatBytes(s.min),
    max: formatBytes(s.max),
    last: formatBytes(s.last),
  });
}

function when(at: number): string {
  return new Date(at * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}
</script>

<div class="flex flex-col gap-4">
  {#if frame}
    <dl class="grid gap-4">
      {#each dayUplinks(v.days) as name (name)}
        {@const daily = dailyTraffic(v.days, name)}
        <div>
          <dt class="text-sm">{m.usage_daily({ uplink: uplinkLabel(name) })}</dt>
          <dd>
            <TimeSeriesChart
              timestamps={daily.timestamps}
              series={[
                { id: 'rx', label: m.chart_down(), tone: 'accent', values: daily.rx },
                { id: 'tx', label: m.chart_up(), tone: 'ok', values: daily.tx },
              ]}
              window={frame}
              unit="bytes"
              timeAxis="days"
              utc={true}
              label={m.usage_daily({ uplink: uplinkLabel(name) })}
              summary={`${describe(m.chart_down(), daily.rx)}; ${describe(m.chart_up(), daily.tx)}`}
            />
          </dd>
        </div>
      {/each}
    </dl>
  {/if}
  <div class="flex flex-col gap-2 border-t border-border pt-4">
    <div class="flex items-center gap-1">
      <GroupHeading label={uptimeTitle} />
      <InfoTip topic={uptimeTitle} text={m.usage_uptime_note()} />
    </div>
    {#each v.uptime.availability as a (a.name)}
      <p class="text-sm">{m.usage_availability({ uplink: uplinkLabel(a.name), percent: usedPercent(a.up_samples, a.samples) })}</p>
    {/each}
    {#if v.uptime.events.length === 0}
      <p class="text-sm text-muted-foreground">{m.usage_no_events()}</p>
    {:else}
      <ul class="grid gap-1 text-sm">
        {#each recentEvents(v.uptime.events) as e, i (i)}
          <li class="flex justify-between gap-2">
            <span>
              {e.kind === 'boot' ? m.usage_event_boot() : e.kind === 'up' ? m.usage_event_up({ uplink: uplinkLabel(e.uplink ?? '') }) : m.usage_event_down({ uplink: uplinkLabel(e.uplink ?? '') })}
            </span>
            <span class="text-muted-foreground tabular-nums">{when(e.at)}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</div>
