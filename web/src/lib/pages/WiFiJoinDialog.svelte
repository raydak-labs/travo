<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import { FieldError } from '#lib/components/ui/field';
import Label from '#lib/components/ui/label/label.svelte';
import type { JoinWiFiInputBody, Network, WiFiSummary } from '../api/gen';
import { m } from '../paraglide/messages.js';
import SecretInput from '../ui/SecretInput.svelte';
import { apsMovedByJoin } from '../wifi-move';

let {
  network,
  summary,
  connected = false,
  busy = false,
  submit,
  save,
  close,
  returnFocus = null,
}: {
  network: Network;
  summary?: WiFiSummary;
  /** The router is on this network now. */
  connected?: boolean;
  busy?: boolean;
  submit: (body: JoinWiFiInputBody) => void;
  /** Stores the credentials without touching the uplink; resolves to an error message or nothing. */
  save?: (body: JoinWiFiInputBody) => Promise<string | undefined>;
  close: () => void;
  returnFocus?: HTMLElement | null;
} = $props();
let open = $state(true);
const moved = $derived(apsMovedByJoin(summary, network.bands));
let key = $state('');
const formId = $props.id();
let saving = $state(false);
let saveError = $state('');
let form = $state<HTMLFormElement | null>(null);

function body(): JoinWiFiInputBody {
  return { ssid: network.ssid, security: network.security, key };
}

function onSubmit(event: SubmitEvent) {
  event.preventDefault();
  if (busy || saving) return;
  submit(body());
  open = false;
  key = '';
}

async function onSave() {
  if (!save || busy || saving || !form?.reportValidity()) return;
  saving = true;
  saveError = '';
  // On failure the key stays in this open dialog only, so the operator can retry.
  const error = await save(body());
  saving = false;
  if (error) {
    saveError = error;
    return;
  }
  open = false;
  key = '';
}

function onClose() {
  key = '';
  close();
}
</script>

<Dialog.Root bind:open onOpenChange={(value) => { if (!value) key = ''; }}>
  <Dialog.Content portalProps={{ disabled: typeof window === "undefined" }}
 onInteractOutside={(event) => event.preventDefault()}
 onCloseAutoFocus={(event) => { event.preventDefault(); if (returnFocus instanceof HTMLElement) returnFocus.focus(); onClose(); }}>
    <Dialog.Header>
      <Dialog.Title level={2} class="leading-snug break-words">{m.wifi_join_network({ ssid: network.ssid })}</Dialog.Title>
    </Dialog.Header>
    <form id="{formId}-form" class="grid gap-4" onsubmit={onSubmit} bind:this={form}>
    {#if connected}
      <p class="text-sm text-muted-foreground" role="note">
        {network.security === 'open' ? m.wifi_join_connected_open() : m.wifi_join_connected()}
      </p>
    {/if}
    {#if moved.length > 0}
      <p class="text-sm text-muted-foreground" role="note">{m.wifi_join_moves_ap({ ssid: moved.join(', ') })}</p>
    {/if}
    {#if network.security !== 'open'}
      <div class="grid gap-2">
        <Label for="{formId}-key">{m.wifi_join_key()}</Label>
        <SecretInput
          id="{formId}-key"
          bind:value={key}
          autocomplete="off"
          required
          minlength={8}
          maxlength={63}
          disabled={busy || saving}
        />
      </div>
    {/if}
    {#if save}
      <p class="text-sm text-muted-foreground">{m.wifi_join_saves()}</p>
    {/if}
    {#if saveError}
      <FieldError>{saveError}</FieldError>
    {/if}
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => open = false}>
        {m.wifi_join_cancel()}
      </Button>
      {#if save}
        <Button variant="outline" type="button" disabled={busy || saving} aria-busy={saving} onclick={onSave}>
          {m.wifi_save_action()}
        </Button>
      {/if}
      <Button type="submit" form="{formId}-form" disabled={busy || saving}>
        {m.wifi_join_action()}
      </Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
