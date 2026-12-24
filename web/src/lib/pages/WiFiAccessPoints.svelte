<script lang="ts">
import RadioTower from '@lucide/svelte/icons/radio-tower';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import type { TxnBody, WiFiSummary } from '../api/gen';
import { getGetWiFiAccessPointsQueryKey, getGetWiFiGuestQueryKey } from '../api/gen';
import { fetchAccessPoints, fetchGuest, updateAccessPoint, updateGuest } from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import GroupHeading from '../ui/GroupHeading.svelte';
import LoadState from '../ui/LoadState.svelte';
import SecretInput from '../ui/SecretInput.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { bandLabel } from '../wifi';
import WiFiShareDialog from './WiFiShareDialog.svelte';

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;

let {
  busy = false,
  live,
  apply,
}: {
  busy?: boolean;
  /** The live WiFi status; an enabled AP that is not up is marked. */
  live?: WiFiSummary;
  // send(acknowledge) builds the request; the page owns the transaction flow.
  apply: (ssid: string, send: (acknowledge: boolean) => Send) => void;
} = $props();

const aps = apiQuery(() => getGetWiFiAccessPointsQueryKey(), fetchAccessPoints);
const guest = apiQuery(() => getGetWiFiGuestQueryKey(), fetchGuest);
// Editing target: an AP section, or 'guest' for the guest network.
let editing = $state<{ section: string; enabled: boolean }>();
let sharing = $state<{ section: string; ssid: string }>();
let open = $state(false);
const formId = $props.id();
let ssid = $state('');
let key = $state('');

function edit(section: string, current: string, enabled: boolean) {
  editing = { section, enabled };
  ssid = current;
  key = '';
  open = true;
}

function send(section: string, body: { ssid: string; enabled: boolean; key?: string }) {
  const request = (acknowledge: boolean) => {
    const full = acknowledge ? { ...body, acknowledge_lockout: true } : body;
    return section === 'guest' ? () => updateGuest(full) : () => updateAccessPoint(section, full);
  };
  apply(body.ssid, request);
}

// Without a live entry the AP's radio tells: a radio that is down lists no interfaces.
// null: the router could not read the AP's state.
function isUp(section: string, radio?: string): boolean | null {
  const ap = live?.aps.find((it) => it.section === section);
  if (ap) return ap.up;
  return live?.radios.find((it) => it.name === radio)?.up !== false;
}
const confirm = createConfirm();

// Turning an AP off drops its clients; enabling, or editing an off AP, needs no question.
async function toggle(section: string, current: string, enabled: boolean) {
  if (enabled) {
    const ok = await confirm.ask({
      title: m.wifi_ap_disable_title({ ssid: current }),
      description: m.wifi_ap_disable_body({ ssid: current }),
      action: m.wifi_ap_disable(),
      tone: 'danger',
    });
    if (!ok) return;
  }
  send(section, { ssid: current, enabled: !enabled });
}

function save(event: SubmitEvent) {
  event.preventDefault();
  if (!editing || busy) return;
  send(editing.section, { ssid, enabled: editing.enabled, ...(key ? { key } : {}) });
  key = '';
  open = false;
}
</script>

{#snippet share(section: string, ssid: string)}
  <Button variant="outline" size="sm" type="button" aria-label={m.wifi_share_name({ ssid })} onclick={() => (sharing = { section, ssid })}>{m.wifi_share()}</Button>
{/snippet}

{#snippet problem(up: boolean | null)}
  {#if up === false}<Status kind="danger">{m.wifi_down()}</Status>{:else if up === null}<Status kind="neutral">{m.wifi_unknown()}</Status>{/if}
{/snippet}

<LoadState {...loadView(aps)}>
  {#if aps.data?.length === 0}
    <EmptyState icon={RadioTower} title={m.wifi_none()} />
  {:else if aps.data}
    <div>
      {#each aps.data.filter((ap) => ap.section !== 'guest') as ap (ap.section)}
        <SettingsRow label={ap.ssid} description={ap.guest ? `${bandLabel(ap.band)} · ${m.wifi_ap_guest()}` : bandLabel(ap.band)}>
          {#snippet control()}
            {#if ap.enabled}{@render problem(isUp(ap.section, ap.radio))}{/if}
            {#if ap.enabled}{@render share(ap.section, ap.ssid)}{/if}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => edit(ap.section, ap.ssid, ap.enabled)}>{m.wifi_ap_edit()}</Button>
            <Switch id="ap-{ap.section}" aria-label={m.wifi_ap_switch({ ssid: ap.ssid })} disabled={busy}
              bind:checked={() => ap.enabled, () => toggle(ap.section, ap.ssid, ap.enabled)} />
          {/snippet}
        </SettingsRow>
      {/each}
    </div>
  {/if}
</LoadState>

<div class="flex flex-col gap-1 border-t border-border pt-4">
  <GroupHeading label={m.wifi_guest_title()} />
  <LoadState {...loadView(guest)}>
    {#if guest.data}
      {@const g = guest.data}
      <SettingsRow label={g.configured ? g.ssid : m.wifi_guest_none()} description={m.wifi_guest_hint({ subnet: g.subnet })}>
        {#snippet control()}
          {#if g.configured}
            {#if g.enabled}{@render problem(isUp('guest'))}{/if}
            {#if g.enabled}{@render share('guest', g.ssid)}{/if}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => edit('guest', g.ssid, g.enabled)}>{m.wifi_ap_edit()}</Button>
            <Switch id="ap-guest" aria-label={m.wifi_ap_switch({ ssid: g.ssid })} disabled={busy}
              bind:checked={() => g.enabled, () => toggle('guest', g.ssid, g.enabled)} />
          {:else}
            <Button variant="outline" size="sm" type="button" disabled={busy} aria-label={m.wifi_guest_setup()} onclick={() => edit('guest', '', true)}>{m.uplink_card_setup()}</Button>
          {/if}
        {/snippet}
      </SettingsRow>
    {/if}
  </LoadState>
</div>

<Dialog.Root bind:open onOpenChange={(value) => { if (!value) key = ''; }}>
<Dialog.Content portalProps={{ disabled: typeof window === "undefined" }} showCloseButton={false}
 aria-label={m.wifi_ap_edit_dialog()} class="w-[min(90vw,26rem)] rounded-lg border border-border bg-surface p-5 text-fg">
  <form class="space-y-4" onsubmit={save}>
    <Dialog.Title level={2} class="text-lg font-semibold">{editing?.section === 'guest' ? m.wifi_guest_title() : m.wifi_ap_edit_dialog()}</Dialog.Title>
    <Label class="grid gap-2">
      {m.wifi_ap_ssid()}
      <Input bind:value={ssid} required maxlength={32} disabled={busy} />
    </Label>
    <div class="grid gap-2">
      <Label for="{formId}-key">{m.wifi_ap_key()}</Label>
      <SecretInput id="{formId}-key" aria-describedby="{formId}-key-hint" bind:value={key} autocomplete="new-password" minlength={8} maxlength={63} disabled={busy}
        required={editing?.section === 'guest' && !guest.data?.configured} />
      <span id="{formId}-key-hint" class="text-sm text-muted-foreground">{m.wifi_ap_key_hint()}</span>
    </div>
    <div class="flex justify-end gap-2">
      <Button variant="outline" type="button" onclick={() => (open = false)}>{m.wifi_join_cancel()}</Button>
      <Button type="submit" disabled={busy}>{m.wifi_ap_save()}</Button>
    </div>
  </form>
</Dialog.Content>
</Dialog.Root>

<WiFiShareDialog ap={sharing} close={() => (sharing = undefined)} />
<ConfirmDialog {confirm} />
