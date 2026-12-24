<script lang="ts">
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import { toggleUplink, type Uplink, warningText } from '../failover';
import type { FailoverControl } from '../failover-control.svelte';
import { m } from '../paraglide/messages.js';
import { loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

// Failover under the uplinks list: on or off, and which uplinks it may use. The list's footer applies
// a changed selection.
let {
  control: failover,
  order,
  label,
  busy,
}: {
  control: FailoverControl;
  order: Uplink[];
  label: (uplink: Uplink) => string;
  busy: boolean;
} = $props();
</script>

<LoadState {...loadView(failover.query)}>
  {#if failover.data}
    {@const st = failover.data}
    <div class="border-t border-border pt-4">
      <SettingsRow label={m.failover_title()} for="failover-enabled" info={m.failover_info()}
        description={st.installed ? m.failover_help() : `${m.failover_help()} ${m.failover_install_note()}`}>
        {#snippet below()}
          <div role="group" aria-label={m.failover_uplinks()} class="mt-2 flex flex-wrap gap-x-5 gap-y-2">
            {#each order as uplink (uplink)}
              <Label class="font-normal">
                <Checkbox id="failover-{uplink}" checked={failover.selected.includes(uplink)} disabled={busy || !failover.known}
                  onCheckedChange={() => failover.pick(toggleUplink(failover.selected, uplink))} />{label(uplink)}
              </Label>
            {/each}
          </div>
          {#if failover.selected.length < 2}<p class="mt-1 text-xs text-muted-foreground">{m.failover_pick_two()}</p>{/if}
        {/snippet}
        {#snippet control()}
          {#if st.blocked}
            <Status kind="warn">{m.failover_blocked()}</Status>
          {:else if st.enabled && !(st.active && st.running)}
            <Status kind="warn">{m.failover_state_not_running()}</Status>
          {/if}
          <Switch id="failover-enabled" disabled={busy || (!failover.on && (!failover.known || failover.selected.length < 2))}
            bind:checked={() => failover.on, (next) => void (next ? failover.apply() : failover.stop())} />
        {/snippet}
      </SettingsRow>
    </div>
    {#if st.warnings.length > 0}
      <ul class="flex flex-col gap-1">
        {#each st.warnings as w (w.section + w.reason)}<li><Status kind="warn">{warningText(w)}</Status></li>{/each}
      </ul>
    {/if}
  {/if}
</LoadState>
