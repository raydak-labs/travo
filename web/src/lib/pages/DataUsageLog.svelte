<script lang="ts">
import type { DataUsageView } from '../api/data-usage';
import { recentEvents, usedPercent } from '../data-usage';
import { m } from '../paraglide/messages.js';
import { uplinkLabel } from '../topology-labels';

// When the router restarted and which uplinks came and went.
let { view: v }: { view: DataUsageView } = $props();

function when(at: number): string {
  return new Date(at * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}
</script>

<div class="flex flex-col gap-2">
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
