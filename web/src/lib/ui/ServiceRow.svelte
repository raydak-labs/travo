<script lang="ts">
import type { Snippet } from 'svelte';

// One service on the Services overview: name and what it does left, its state and actions right
// (below on phones).
let {
  title,
  description,
  status,
  actions,
}: { title: string; description?: string; status?: Snippet; actions?: Snippet } = $props();
const headingId = $props.id();
</script>

<li
  aria-labelledby={headingId}
  class="flex flex-col gap-x-6 gap-y-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between"
>
  <div class="min-w-0">
    <h3 id={headingId} class="text-sm font-medium">{title}</h3>
    {#if description}<p class="text-sm text-muted-foreground">{description}</p>{/if}
  </div>
  <div class="flex shrink-0 items-center gap-3">
    {@render status?.()}
    {#if actions}<div class="flex items-center gap-1 max-sm:ml-auto">{@render actions()}</div>{/if}
  </div>
</li>
