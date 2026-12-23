<script lang="ts">
import { slide } from 'svelte/transition';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import type { MACPolicy, SetMACInputBody, TxnBody } from '../api/gen';
import { updateUplinkMAC } from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { loadView, type QueryView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import { motion } from '../ui/motion';
import RangeToggle from '../ui/RangeToggle.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { macModeLabel } from '../wifi';

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;

// The address the WiFi uplink shows. The parent owns the transaction; the dialog closes when it starts,
// because its Keep or Roll back is on the page.
let {
  open = $bindable(false),
  policy,
  busy = false,
  apply,
}: {
  open?: boolean;
  policy: QueryView<MACPolicy | null>;
  busy?: boolean;
  apply: (label: string, send: Send) => Promise<boolean>;
} = $props();

type Mode = keyof typeof macModeLabel;
const modes = (['default', 'random', 'custom'] as const).map((value) => ({
  value,
  label: macModeLabel[value](),
}));
let picked = $state<Mode>();
let custom = $state<string>();
const formId = $props.id();
const mode = $derived(picked ?? policy.data?.mode ?? 'default');
const address = $derived(custom ?? policy.data?.configured ?? '');
const canSave = $derived(
  !busy && picked !== undefined && (picked === 'custom' || picked !== policy.data?.mode),
);

function reset() {
  picked = undefined;
  custom = undefined;
}

// A refusal opens the dialog again with what was entered.
async function send(body: SetMACInputBody) {
  open = false;
  if (await apply(m.wifi_mac_title(), () => updateUplinkMAC(body))) reset();
  else open = true;
}

function save(event: SubmitEvent) {
  event.preventDefault();
  if (canSave) void send(mode === 'custom' ? { mode, macaddr: address.trim() } : { mode });
}
</script>

<Dialog.Root bind:open onOpenChange={(value) => { if (!value) reset(); }}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.wifi_mac_title()}</Dialog.Title>
      <Dialog.Description>{m.wifi_mac_description()}</Dialog.Description>
    </Dialog.Header>
    <LoadState {...loadView(policy)}>
      {#if policy.data === null}
        <Status kind="neutral">{m.wifi_mac_no_uplink()}</Status>
      {:else if policy.data}
        {@const p = policy.data}
        <form id={formId} onsubmit={save}>
          <SettingsRow label={m.wifi_mac_mode_label()}
            description={m.wifi_mac_current({ mode: macModeLabel[p.mode](), mac: p.effective ?? m.wifi_unknown() })}>
            {#snippet control()}
              <RangeToggle label={m.wifi_mac_mode_label()} disabled={busy} options={modes}
                bind:value={() => mode, (next) => { picked = next; }} />
            {/snippet}
          </SettingsRow>
          {#if mode === 'custom'}
            <div class="mt-3 border-t border-border pt-3" transition:slide={motion()}>
              <SettingsRow label={m.wifi_mac_custom_label()} for="wifi-mac-custom">
                {#snippet control()}
                  <Input id="wifi-mac-custom" bind:value={() => address, (next) => { custom = next; }} required pattern={'[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}'} placeholder="02:11:22:33:44:55" class="w-48 font-mono" disabled={busy}
                    oninput={() => { picked = 'custom'; }} />
                  <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => send({ mode: 'clone' })}>{m.wifi_mac_clone()}</Button>
                {/snippet}
              </SettingsRow>
            </div>
          {/if}
        </form>
      {/if}
    </LoadState>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { open = false; reset(); }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={!canSave}>{m.wifi_mac_save()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
