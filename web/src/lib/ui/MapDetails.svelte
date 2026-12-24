<script lang="ts">
import type { Snippet } from 'svelte';
import * as HoverCard from '#lib/components/ui/hover-card';
import { m } from '../paraglide/messages.js';

// A node of the network map: a link to its settings page whose details open on hover and focus.
// Touch has no hover, so there a tap opens the details and their link leads on.
let {
  href,
  label,
  class: className = '',
  children,
  details,
}: { href: string; label?: string; class?: string; children: Snippet; details: Snippet } = $props();

let open = $state(false);
let touch = false;
let wasOpen = false;
let tapped = false;

function onpointerdown(event: PointerEvent) {
  touch = event.pointerType !== 'mouse'; // fingers and pens
  // Read before the card closes itself on a press outside of it.
  wasOpen = open;
}
function onclick(event: MouseEvent) {
  // A click without a pointer (keyboard, screen reader) follows the link.
  if (!touch || event.detail === 0) return;
  event.preventDefault();
  // A pen that hovered first has the card open already: its tap keeps it.
  open = !(wasOpen && tapped);
  tapped = open;
}
$effect(() => {
  if (!open) tapped = false;
});
</script>

<HoverCard.Root bind:open openDelay={150} closeDelay={100}>
  <HoverCard.Trigger {onpointerdown} {onclick}>
    {#snippet child({ props })}
      <!-- Enter follows it, so it is announced as the link it is, not as a button for the card. -->
      <a {...props} role={undefined} aria-haspopup={undefined} aria-expanded={undefined} aria-controls={undefined}
        {href} aria-label={label} class="focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none {className}">
        {@render children()}
      </a>
    {/snippet}
  </HoverCard.Trigger>
  <HoverCard.Content side="bottom" class="w-72" portalProps={{ disabled: typeof window === 'undefined' }}>
    {@render details()}
    <a {href} class="mt-3 block text-right text-xs font-medium text-primary hover:underline">{m.topology_open_settings()}</a>
  </HoverCard.Content>
</HoverCard.Root>
