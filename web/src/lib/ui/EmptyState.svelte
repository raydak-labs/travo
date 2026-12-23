<script lang="ts">
import type { Component, Snippet } from 'svelte';
import * as Empty from '#lib/components/ui/empty';

// "Nothing here yet" content. A failed load is never empty: LoadState shows that.
let {
  icon: Icon,
  title,
  text,
  action,
}: {
  icon: Component<{ size?: number; class?: string; 'aria-hidden'?: 'true' }>;
  title: string;
  text?: string;
  action?: Snippet;
} = $props();
</script>

<Empty.Root class="gap-3 px-4 py-6">
  <Empty.Header>
    <Empty.Media variant="icon"><Icon aria-hidden="true" /></Empty.Media>
    <Empty.Title class="text-sm">{title}</Empty.Title>
    {#if text}<Empty.Description>{text}</Empty.Description>{/if}
  </Empty.Header>
  {#if action}<Empty.Content>{@render action()}</Empty.Content>{/if}
</Empty.Root>
