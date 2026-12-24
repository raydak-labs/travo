<script lang="ts">
import type { Snippet } from 'svelte';
import * as Item from '#lib/components/ui/item';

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

<li aria-labelledby={headingId}>
  <Item.Root class="gap-x-6 gap-y-2 rounded-none border-0 px-0 py-3 max-sm:flex-col max-sm:items-stretch [li:first-child>&]:pt-0 [li:last-child>&]:pb-0">
    <Item.Content class="min-w-0">
      <Item.Title><h3 id={headingId}>{title}</h3></Item.Title>
      {#if description}<Item.Description class="line-clamp-none">{description}</Item.Description>{/if}
    </Item.Content>
    <Item.Actions class="shrink-0 gap-3">
      {@render status?.()}
      {#if actions}<div class="flex items-center gap-1 max-sm:ml-auto">{@render actions()}</div>{/if}
    </Item.Actions>
  </Item.Root>
</li>
