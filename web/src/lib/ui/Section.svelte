<script lang="ts">
import type { Snippet } from 'svelte';
import { slide } from 'svelte/transition';
import Root from '#lib/components/ui/card/card.svelte';
import Action from '#lib/components/ui/card/card-action.svelte';
import Content from '#lib/components/ui/card/card-content.svelte';
import Description from '#lib/components/ui/card/card-description.svelte';
import Footer from '#lib/components/ui/card/card-footer.svelte';
import Header from '#lib/components/ui/card/card-header.svelte';
import InfoTip from './InfoTip.svelte';
import { motion } from './motion';

// One block of a page: its title (the h2; PageHeader owns the h1) stands on the page, its rows sit on
// one quiet surface below. A section whose title line says it all (a switch) has no surface.
let {
  title,
  description,
  info,
  actions,
  footer,
  footerOpen = true,
  bare = false,
  children,
}: {
  title: string;
  description?: string;
  /** The longer explanation behind an info button beside the title. */
  info?: string;
  actions?: Snippet;
  /** Bottom right of the surface: the one Save of an edit form. */
  footer?: Snippet;
  /** False hides the footer: nothing to save yet. It slides in with the first edit. */
  footerOpen?: boolean;
  /** The children bring their own surface (a StatStrip). */
  bare?: boolean;
  children?: Snippet;
} = $props();
const headingId = $props.id();
</script>

<section aria-labelledby={headingId} class="flex min-w-0 flex-col gap-3">
  <!-- Title and actions share one line, as high as a button with or without one. -->
  <Header class="flex flex-wrap items-center justify-between gap-x-4 gap-y-0.5 rounded-none px-0">
    <div class="flex min-h-8 min-w-0 items-center gap-1">
      <h2 id={headingId} class="text-[0.9375rem] leading-normal font-semibold">{title}</h2>
      {#if info}<InfoTip topic={title} text={info} />{/if}
    </div>
    {#if actions}<Action class="flex flex-wrap items-center gap-2 self-center">{@render actions()}</Action>{/if}
    {#if description}<Description class="w-full">{description}</Description>{/if}
  </Header>
  {#if bare}
    {@render children?.()}
  {:else if children || (footer && footerOpen)}
    <!-- Empty blocks (closed aria-live regions) take no gap; a surface without content (or with only a
         closed collapsible) hides. -->
    <Root class="gap-0 py-0 shadow-none ring-border [--card-spacing:--spacing(4)] [&:not(:has(>[data-slot=card-content]>:not(:empty),[data-slot=card-footer]>*))]:hidden has-[>[data-slot=card-content]>[data-state=closed]:only-child]:hidden">
      {#if children}<Content class="@container/section gap-4 py-(--card-spacing) [&:not(:has(>:not(:empty)))]:hidden [&>:empty]:hidden">{@render children()}</Content>{/if}
      {#if footer && footerOpen}
        <div transition:slide={motion()}>
          <Footer class="flex-wrap justify-end gap-2 rounded-none border-t border-border py-3 [&:not(:has(>*))]:hidden">{@render footer()}</Footer>
        </div>
      {/if}
    </Root>
  {/if}
</section>
