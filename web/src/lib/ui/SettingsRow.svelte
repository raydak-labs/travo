<script lang="ts">
import type { Component, Snippet } from 'svelte';
import * as Field from '#lib/components/ui/field';
import InfoTip from './InfoTip.svelte';

// Label and description left, control right; a control too wide for the row wraps below it. Consecutive rows get
// a divider, so a section never wraps them by hand; the outer rows add no padding to the card's own.
// Rows of an ordered list sit in one <li> each, so the divider also looks at the list item.
let {
  icon: Icon,
  label,
  description,
  info,
  for: forId,
  control,
  below,
  top = false,
}: {
  /** Before the label: tells the kinds of a list apart. */
  icon?: Component<{ size?: number; class?: string; 'aria-hidden'?: 'true' }>;
  label: string;
  description?: string;
  /** The longer explanation behind an info button beside the label. */
  info?: string;
  for?: string;
  control: Snippet;
  /** Under the description, full width of the text column: a load error with its Retry. */
  below?: Snippet;
  /** Top-align label and control, for a control taller than one line (textarea). */
  top?: boolean;
} = $props();
</script>

<Field.Field
  orientation="horizontal"
  data-slot="settings-row"
  class="flex-wrap justify-between gap-x-3 gap-y-2 py-3 sm:gap-x-6 {top ? 'items-start' : 'items-center has-[>[data-slot=field-content]]:items-center'} [:not(li)>&:first-child]:pt-0 [:not(li)>&:last-child]:pb-0 [li:first-child>&]:pt-0 [li:last-child>&]:pb-0 [[data-slot=settings-row]+&]:border-t [[data-slot=settings-row]+&]:border-border [li+li>&]:border-t [li+li>&]:border-border"
>
  <!-- Narrow: a small control (switch, chip) stays on the right; a wide one wraps below. -->
  <Field.Content class="min-w-0 {description ? 'basis-44' : 'basis-28'}">
    <div class="flex min-w-0 items-center gap-1">
      {#if Icon}<Icon aria-hidden="true" size={16} class="mr-1 shrink-0 text-muted-foreground" />{/if}
      {#if forId}
        <Field.Label for={forId} class="break-words">{label}</Field.Label>
      {:else}
        <Field.Title class="break-words">{label}</Field.Title>
      {/if}
      {#if info}<InfoTip topic={label} text={info} />{/if}
    </div>
    {#if description}<Field.Description class="wrap-anywhere">{description}</Field.Description>{/if}
    {#if below}{@render below()}{/if}
  </Field.Content>
  <!-- Text fields (w-64) take the full width in a narrow section and on phones. -->
  <div class="flex flex-wrap items-center gap-2 has-[>[aria-haspopup=menu]]:ml-auto has-[>[aria-haspopup=dialog]]:ml-auto max-sm:has-[>.w-64]:w-full max-sm:[&>.w-64]:w-full @max-md/section:has-[>.w-64]:w-full @max-md/section:[&>.w-64]:w-full">{@render control()}</div>
</Field.Field>
