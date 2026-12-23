<script lang="ts">
import type { DataUsageView } from '../api/data-usage';
import { dailyTraffic, dayFrame, dayUplinks } from '../data-usage';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { summarize } from '../stats-history';
import { uplinkLabel } from '../topology-labels';
import TimeSeriesChart from '../ui/TimeSeriesChart.svelte';

// Daily traffic, one chart per uplink.
let { view: v }: { view: DataUsageView } = $props();
const frame = $derived(dayFrame(v.days));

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
</script>

  {#if frame}
    <dl class="grid gap-x-10 gap-y-6 @4xl/page:grid-cols-2">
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
