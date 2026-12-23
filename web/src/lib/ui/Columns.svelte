<script lang="ts">
import type { Snippet } from 'svelte';

// Two columns of sections where the page is wide enough, one below the other where it is not. Each
// column keeps its own height: nothing is stretched to match its neighbour.
let { first, second }: { first: Snippet; second: Snippet } = $props();
</script>

<div data-slot="columns" class="grid items-start gap-8 @4xl/page:grid-cols-2">
  <div class="flex min-w-0 flex-col gap-8">{@render first()}</div>
  <div class="flex min-w-0 flex-col gap-8">{@render second()}</div>
</div>
