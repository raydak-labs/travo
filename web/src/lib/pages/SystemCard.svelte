<script lang="ts">
import ChevronRight from '@lucide/svelte/icons/chevron-right';
import Button from '#lib/components/ui/button/button.svelte';
import Progress from '#lib/components/ui/progress/progress.svelte';
import { alertMessage } from '../alerts';
import type { Alert, SystemInfoBody } from '../api/gen';
import { formatBytes, formatLoad, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { href } from '../router';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import Section from '../ui/Section.svelte';
import Stat from '../ui/Stat.svelte';
import StatStrip from '../ui/StatStrip.svelte';
import Status from '../ui/Status.svelte';

// CPU, memory, storage and uptime in one card. The daemon's own memory_low warning shows here
// (warnings stay on their pages; the banner shows danger and info).
let {
  resources,
  alerts = [],
}: {
  resources: { status: LoadStatus; data?: SystemInfoBody; retry: () => void };
  alerts?: Alert[];
} = $props();

const used = (b: { total_bytes: number; available_bytes: number }) =>
  Math.max(0, b.total_bytes - b.available_bytes);
const percent = (b: { total_bytes: number; available_bytes: number }) =>
  b.total_bytes === 0 ? 0 : Math.round((used(b) / b.total_bytes) * 100);
const memoryWarning = $derived(alerts.find((a) => a.code === 'memory_low'));
</script>

<Section title={m.dashboard_resources()} bare>
  {#snippet actions()}
    <Button variant="ghost" size="sm" class="-mr-2.5" href={href('/system')}>{m.dashboard_system_open()}<ChevronRight aria-hidden="true" /></Button>
  {/snippet}
  <LoadState status={resources.status} retry={resources.retry} stale={resources.data !== undefined}>
    {#if resources.data}
      {@const d = resources.data}
      {#if memoryWarning}<Status kind="warn">{alertMessage(memoryWarning)}</Status>{/if}
      <StatStrip>
        {#each [[m.system_memory(), d.memory], [m.system_storage(), d.storage]] as const as [label, b] (label)}
          <Stat {label}>
            {#snippet value()}
              {#if b.total_bytes === 0}
                <span class="text-sm font-normal text-muted-foreground">{m.dashboard_unavailable()}</span>
              {:else}
                {percent(b)}%
              {/if}
            {/snippet}
            {#snippet detail()}
              {#if b.total_bytes > 0}
                <Progress value={percent(b)} aria-label={label} class="mb-2" />
                {m.system_used_of({ used: formatBytes(used(b)), total: formatBytes(b.total_bytes) })}
              {/if}
            {/snippet}
          </Stat>
        {/each}
        <Stat label={m.dashboard_cpu_load()}>
          {#snippet value()}{formatLoad(d.load.slice(0, 1))}{/snippet}
        </Stat>
        <Stat label={m.system_uptime()}>
          {#snippet value()}{formatUptime(d.uptime_seconds)}{/snippet}
        </Stat>
      </StatStrip>
    {/if}
  </LoadState>
</Section>
