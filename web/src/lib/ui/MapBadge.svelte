<script lang="ts">
import * as Tooltip from '#lib/components/ui/tooltip';
import type { StatusKind } from './status';

// A compact square-cornered outline badge for the network map: the colour carries the state
// (green on, grey off, amber or red only for a problem) and the label stays one word. The state
// is spelled out for screen readers and in the tooltip, which opens on focus too, so colour is never the only signal.
let {
  label,
  state,
  kind,
  href,
}: { label: string; state: string; kind: StatusKind; href?: string } = $props();

const tone: Record<StatusKind, string> = {
  ok: 'border-ok/60 text-ok',
  info: 'border-info/60 text-info',
  warn: 'border-warn/60 text-warn',
  danger: 'border-danger/60 text-danger',
  neutral: 'border-border text-muted-foreground',
  stale: 'border-border text-muted-foreground opacity-60',
};
const cls = $derived(
  `inline-flex min-h-6 items-center rounded-[2px] @min-[34rem]/map:min-h-0 border px-[5px] py-[3px] text-[11px] leading-none font-medium whitespace-nowrap ${tone[kind]}`,
);
</script>

<Tooltip.Provider>
  <Tooltip.Root>
    <Tooltip.Trigger>
      {#snippet child({ props: { type: _type, ...props } })}
        {#if href}
          <a {...props} {href} class="{cls} hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none" data-kind={kind}>
            {label}<span class="sr-only">: {state}</span>
          </a>
        {:else}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <span {...props} tabindex="0" class="{cls} focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none" data-kind={kind}>{label}<span class="sr-only">: {state}</span></span>
        {/if}
      {/snippet}
    </Tooltip.Trigger>
    <Tooltip.Content>{label}: {state}</Tooltip.Content>
  </Tooltip.Root>
</Tooltip.Provider>
