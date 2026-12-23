<script lang="ts">
import type { Snippet } from 'svelte';

// A few key figures side by side on one surface, split by hairlines; two per row where it is narrow.
let { children }: { children: Snippet } = $props();
</script>

<div class="@container/stats">
<dl class="grid grid-cols-2 gap-px overflow-hidden rounded-xl bg-border text-sm ring-1 ring-border @lg/stats:grid-cols-4">
  {@render children()}
</dl>
</div>
