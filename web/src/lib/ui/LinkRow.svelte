<script lang="ts">
import ChevronRight from '@lucide/svelte/icons/chevron-right';
import type { Snippet } from 'svelte';
import * as Item from '#lib/components/ui/item';
import LoadState from './LoadState.svelte';
import type { LoadStatus } from './load-status';
import StatusDot from './StatusDot.svelte';
import type { StatusKind } from './status';

// A settings row that opens another page: the whole row is the link (stretched over the row)
// and ends in a chevron. A control (switch, value) sits above the link, so using it does not
// navigate.
let {
  href,
  label,
  description,
  detail,
  kind,
  control,
  load,
}: {
  href: string;
  label: string;
  description?: string;
  /** A second line: for a row too narrow for both on one. */
  detail?: string;
  /** The description starts with a state: show its dot. */
  kind?: StatusKind;
  control?: Snippet;
  /** The read behind the row: its error gets the full width below, beside the control it would cover the row. */
  load?: { status: LoadStatus; retry: () => void; stale?: boolean };
} = $props();
const failed = $derived(load?.status.state === 'error');
</script>

<Item.Root
  data-slot="settings-row"
  class="group/link relative gap-x-4 gap-y-2 {failed ? 'flex-wrap' : 'flex-nowrap'} rounded-none border-0 px-0 py-3 first:pt-0 last:pb-0 [[data-slot=settings-row]+&]:border-t [[data-slot=settings-row]+&]:border-border"
>
  <Item.Content class="min-w-0">
    <Item.Title class="line-clamp-none">
      <a {href} class="break-words underline-offset-4 group-hover/link:underline after:absolute after:inset-0 after:rounded-md focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring">{label}</a>
    </Item.Title>
    {#if description}<Item.Description class="line-clamp-none">{#if kind}<StatusDot {kind} />{/if}{description}{#if detail}<span class="block break-words">{detail}</span>{/if}</Item.Description>{/if}
  </Item.Content>
  {#if control}<Item.Actions class="relative z-10 shrink-0">
    {#if load && !failed}
      <LoadState {...load}>{@render control()}</LoadState>
    {:else if !failed || load?.stale}
      <div class="flex items-center gap-2 {failed ? 'opacity-60' : ''}">{@render control()}</div>
    {/if}
  </Item.Actions>{/if}
  <ChevronRight aria-hidden="true" size={16} class="shrink-0 text-muted-foreground transition-transform group-hover/link:translate-x-0.5 group-hover/link:text-foreground" />
  {#if load && failed}
    <div class="relative z-10 w-full"><LoadState {...load}><span></span></LoadState></div>
  {/if}
</Item.Root>
