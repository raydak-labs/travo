<script lang="ts">
import type { Snippet } from 'svelte';
import Root from '#lib/components/ui/card/card.svelte';
import Action from '#lib/components/ui/card/card-action.svelte';
import Content from '#lib/components/ui/card/card-content.svelte';
import Description from '#lib/components/ui/card/card-description.svelte';
import Footer from '#lib/components/ui/card/card-footer.svelte';
import Header from '#lib/components/ui/card/card-header.svelte';
import InfoTip from './InfoTip.svelte';

// One card surface per page section; its title is the section's h2 (PageHeader owns the h1).
let {
  title,
  description,
  info,
  actions,
  footer,
  children,
}: {
  title: string;
  description?: string;
  /** The longer explanation behind an info button beside the title. */
  info?: string;
  actions?: Snippet;
  /** Bottom right of the card: the one Save of an edit form. */
  footer?: Snippet;
  children?: Snippet;
} = $props();
const headingId = $props.id();
</script>

<!-- Phones get the compact card spacing so content keeps most of the 390 px width. -->
<Root role="region" aria-labelledby={headingId} class="h-full gap-4 max-sm:[--card-spacing:--spacing(4)]">
  <!-- Title and actions share one line, as high as a button with or without one, so titles in a
       row of cards line up; the description runs below at full width. -->
  <Header class="-mt-1 flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
    {#if info}
      <div class="flex min-h-8 min-w-0 items-center gap-1">
        <h2 id={headingId} class="text-base leading-normal font-semibold">{title}</h2>
        <InfoTip topic={title} text={info} />
      </div>
    {:else}
      <h2 id={headingId} class="flex min-h-8 min-w-0 items-center text-base leading-normal font-semibold">{title}</h2>
    {/if}
    {#if actions}<Action class="flex flex-wrap items-center gap-2 self-center">{@render actions()}</Action>{/if}
    {#if description}<Description class="w-full">{description}</Description>{/if}
  </Header>
  <!-- Empty blocks (closed aria-live regions) take no gap; content that renders nothing (or a closed collapsible) hides. -->
  {#if children}<Content class="flex-1 gap-4 [&:not(:has(>:not(:empty)))]:hidden [&>:empty]:hidden has-[>[data-state=closed]:only-child]:hidden">{@render children()}</Content>{/if}
  {#if footer}<Footer class="mt-auto flex-wrap justify-end gap-2 [&:not(:has(>*))]:hidden">{@render footer()}</Footer>{/if}
</Root>
