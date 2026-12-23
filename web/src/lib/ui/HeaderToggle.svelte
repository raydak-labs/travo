<script lang="ts">
import Label from '#lib/components/ui/label/label.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import * as Tooltip from '#lib/components/ui/tooltip';
import { m } from '../paraglide/messages.js';
import Status from './Status.svelte';
import type { StatusKind } from './status';

let {
  id,
  label,
  hideLabel = false,
  status,
  kind,
  checked,
  disabled = false,
  stale = false,
  title,
  onchange,
}: {
  id: string;
  label: string;
  /** The label repeats the page title: keep it for screen readers only. */
  hideLabel?: boolean;
  status: string;
  kind: StatusKind;
  checked: boolean;
  disabled?: boolean;
  stale?: boolean;
  title?: string;
  onchange: (checked: boolean) => void;
} = $props();
</script>

<div data-slot="header-toggle" class="inline-flex min-h-8 max-w-full flex-wrap items-center gap-2 rounded-md border border-border bg-card px-2.5 py-1 text-sm shadow-xs">
  <Label for={id} class={hideLabel ? 'sr-only' : disabled ? 'cursor-not-allowed opacity-70' : 'cursor-pointer'}>{label}</Label>
  <Status {kind}>{status}</Status>
  {#if stale}<Status kind="stale">{m.load_stale()}</Status>{/if}
  {#if title}
    <Tooltip.Provider>
      <Tooltip.Root>
        <Tooltip.Trigger>
          {#snippet child({ props: { type: _type, ...props } })}
            {#if disabled}
              <!-- A disabled button gets no hover or focus, so a focusable wrapper carries the hint. -->
              <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
              <span {...props} tabindex="0" role="group" aria-label={label} class="inline-flex rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
                <Switch {id} disabled bind:checked={() => checked, (on) => onchange(on)} />
              </span>
            {:else}
              <Switch {...props} type="button" data-slot="switch" {id} bind:checked={() => checked, (on) => onchange(on)} />
            {/if}
          {/snippet}
        </Tooltip.Trigger>
        <Tooltip.Content>{title}</Tooltip.Content>
      </Tooltip.Root>
    </Tooltip.Provider>
  {:else}
    <Switch {id} {disabled} bind:checked={() => checked, (on) => onchange(on)} />
  {/if}
</div>
