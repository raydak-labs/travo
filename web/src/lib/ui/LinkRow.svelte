<script lang="ts">
import ChevronRight from '@lucide/svelte/icons/chevron-right';
import type { Snippet } from 'svelte';
import * as Item from '#lib/components/ui/item';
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
  below,
  control,
}: {
  href: string;
  label: string;
  description?: string;
  /** A second line: for a row too narrow for both on one. */
  detail?: string;
  /** The description starts with a state: show its dot. */
  kind?: StatusKind;
  /** Under the description: a hint too long to sit beside the control. */
  below?: Snippet;
  control?: Snippet;
} = $props();
</script>

<Item.Root
  data-slot="settings-row"
  class="group/link relative flex-nowrap gap-4 rounded-none border-0 px-0 py-3 first:pt-0 last:pb-0 [[data-slot=settings-row]+&]:border-t [[data-slot=settings-row]+&]:border-border"
>
  <Item.Content class="min-w-0">
    <Item.Title class="line-clamp-none">
      <a {href} class="break-words underline-offset-4 group-hover/link:underline after:absolute after:inset-0 after:rounded-md focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring">{label}</a>
    </Item.Title>
    {#if description}<Item.Description class="line-clamp-none">{#if kind}<StatusDot {kind} />{/if}{description}{#if detail}<span class="block break-words">{detail}</span>{/if}</Item.Description>{/if}
    {#if below}<div class="mt-1">{@render below()}</div>{/if}
  </Item.Content>
  {#if control}<Item.Actions class="relative z-10 shrink-0">{@render control()}</Item.Actions>{/if}
  <ChevronRight aria-hidden="true" size={16} class="shrink-0 text-muted-foreground transition-transform group-hover/link:translate-x-0.5 group-hover/link:text-foreground" />
</Item.Root>
