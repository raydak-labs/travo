<script lang="ts">
import { slide } from 'svelte/transition';
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import type { SetMACInputBody, TxnBody } from '../api/gen';
import { getGetWiFiUplinkMacQueryKey } from '../api/gen';
import { fetchUplinkMAC, updateUplinkMAC } from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import { motion } from '../ui/motion';
import RangeToggle from '../ui/RangeToggle.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;

let { busy = false, apply }: { busy?: boolean; apply: (label: string, send: Send) => void } =
  $props();

const policy = apiQuery(() => getGetWiFiUplinkMacQueryKey(), fetchUplinkMAC);
let custom = $state('');

const modeLabel = {
  default: m.wifi_mac_mode_default,
  random: m.wifi_mac_mode_random,
  custom: m.wifi_mac_mode_custom,
};

type Mode = keyof typeof modeLabel;
const modes = (['default', 'random', 'custom'] as const).map((value) => ({
  value,
  label: modeLabel[value](),
}));
// Custom needs an address first, so picking it only opens the field.
let picking = $state(false);

function choose(mode: Mode) {
  picking = mode === 'custom';
  if (mode !== 'custom') set({ mode });
}

function set(body: SetMACInputBody) {
  apply(m.wifi_mac_title(), () => updateUplinkMAC(body));
}

function submitCustom(event: SubmitEvent) {
  event.preventDefault();
  if (!busy) set({ mode: 'custom', macaddr: custom.trim() });
}
</script>

<LoadState {...loadView(policy)}>
  {#if policy.data === null}
    <Status kind="neutral">{m.wifi_mac_no_uplink()}</Status>
  {:else if policy.data}
    {@const p = policy.data}
    <div>
      <SettingsRow label={m.wifi_mac_mode_label()}
        description={m.wifi_mac_current({ mode: modeLabel[p.mode](), mac: p.effective ?? m.wifi_unknown() })}>
        {#snippet control()}
          <RangeToggle label={m.wifi_mac_mode_label()} disabled={busy} options={modes}
            bind:value={() => (picking ? 'custom' : p.mode), choose} />
        {/snippet}
      </SettingsRow>
      {#if picking || p.mode === 'custom'}
        <div class="mt-3 border-t border-border pt-3" transition:slide={motion()}>
        <SettingsRow label={m.wifi_mac_custom_label()} for="wifi-mac-custom">
          {#snippet control()}
            <form class="flex flex-wrap items-center gap-2" onsubmit={submitCustom}>
              <Input id="wifi-mac-custom" bind:value={custom} required pattern={'[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}'} placeholder="02:11:22:33:44:55" class="w-48 font-mono" disabled={busy} />
              <Button variant="outline" size="sm" type="submit" disabled={busy}>{m.wifi_mac_set()}</Button>
              <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => set({ mode: 'clone' })}>{m.wifi_mac_clone()}</Button>
            </form>
          {/snippet}
        </SettingsRow>
        </div>
      {/if}
    </div>
  {/if}
</LoadState>
