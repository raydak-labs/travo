<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import type { TxnBody } from '../api/gen';
import { getGetWiFiAccessPointsQueryKey } from '../api/gen';
import { fetchAccessPoints, setupAccessPoints } from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import SecretInput from '../ui/SecretInput.svelte';
import Section from '../ui/Section.svelte';
import { wifiNotSetUp } from '../wifi';

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;

// Shown while the router's own WiFi is still as OpenWrt ships it (off and open): the first
// thing a travel router needs. One name and key for every band; the page owns the transaction.
let { busy = false, apply }: { busy?: boolean; apply: (label: string, send: Send) => void } =
  $props();

const aps = apiQuery(() => getGetWiFiAccessPointsQueryKey(), fetchAccessPoints);
let ssid = $state('Travo');
let key = $state('');
const formId = $props.id();

function save(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  const body = { ssid, key };
  apply(ssid, () => setupAccessPoints(body));
  key = '';
}
</script>

{#if aps.isError && !aps.data}
  <Section title={m.wifi_setup_title()}>
    <LoadState {...loadView(aps)}>{null}</LoadState>
  </Section>
{:else if aps.data && wifiNotSetUp(aps.data)}
  <Section title={m.wifi_setup_title()} description={m.wifi_setup_description()}>
    <form class="grid gap-4 sm:max-w-md" onsubmit={save}>
      <Label class="grid gap-2">
        {m.wifi_ap_ssid()}
        <Input bind:value={ssid} required maxlength={32} disabled={busy} />
      </Label>
      <div class="grid gap-2">
        <Label for="{formId}-key">{m.wifi_ap_key()}</Label>
        <SecretInput id="{formId}-key" aria-describedby="{formId}-key-hint" bind:value={key} autocomplete="new-password" required minlength={8} maxlength={63} disabled={busy} />
        <span id="{formId}-key-hint" class="text-sm text-muted-foreground">{m.wifi_setup_key_hint()}</span>
      </div>
      <div>
        <Button type="submit" disabled={busy}>{m.wifi_setup_submit()}</Button>
      </div>
    </form>
  </Section>
{/if}
