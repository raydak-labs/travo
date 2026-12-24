<script lang="ts">
import type { Snippet } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import Skeleton from '#lib/components/ui/skeleton/skeleton.svelte';
import { m } from '../paraglide/messages.js';
import type { LoadStatus } from './load-status';
import Notice from './Notice.svelte';

// stale: a value is already known, so a failed refresh dims it instead of blanking it.
let {
  status,
  retry,
  stale = false,
  children,
}: { status: LoadStatus; retry: () => void; stale?: boolean; children: Snippet } = $props();
</script>

{#if status.state === 'loading' && stale}
  <!-- a retry of a known value: keep it, dimmed, instead of a skeleton -->
  <div class="opacity-60" role="status" aria-live="polite" aria-busy="true">
    <span class="sr-only">{m.load_loading()}</span>
    {@render children()}
  </div>
{:else if status.state === 'loading'}
  <div role="status" aria-live="polite" aria-busy="true">
    <span class="sr-only">{m.load_loading()}</span>
    <Skeleton class="h-5 w-40" />
  </div>
{:else if status.state === 'error'}
  {#if stale}
    <div class="opacity-60">{@render children()}</div>
  {/if}
  <!-- One row on phones too: the message and Retry are short. -->
  <Notice tone="danger" title={stale ? m.load_stale() : undefined} class="flex-row items-center py-2 [&_[data-slot=alert-action]]:pl-0">
    {m.load_error({ cause: status.message })}
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" onclick={retry}>{m.load_retry()}</Button>
    {/snippet}
  </Notice>
{:else}
  {@render children()}
{/if}
