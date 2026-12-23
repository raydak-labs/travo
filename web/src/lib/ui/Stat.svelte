<script lang="ts">
import type { Snippet } from 'svelte';

// One figure of a StatStrip: quiet label, the value as the loud part, optional detail below.
let { label, value, detail }: { label: string; value: Snippet; detail?: Snippet } = $props();
</script>

<div data-slot="stat" class="flex min-w-0 flex-col gap-1 bg-card p-4">
  <dt class="text-muted-foreground">{label}</dt>
  <dd class="text-base font-semibold break-words tabular-nums">{@render value()}</dd>
  {#if detail}<dd class="pt-1 text-xs text-muted-foreground tabular-nums">{@render detail()}</dd>{/if}
</div>
