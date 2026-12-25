<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import Cable from '@lucide/svelte/icons/cable';
import Settings2 from '@lucide/svelte/icons/settings-2';
import Smartphone from '@lucide/svelte/icons/smartphone';
import Wifi from '@lucide/svelte/icons/wifi';
import { tick } from 'svelte';
import { flip } from 'svelte/animate';
import Button from '#lib/components/ui/button/button.svelte';
import * as Tooltip from '#lib/components/ui/tooltip';
import {
  getGetFailoverQueryKey,
  getGetUplinkPriorityQueryKey,
  getGetWiFiProfilesQueryKey,
  getGetWiFiQueryKey,
  getGetWiFiUplinkMacQueryKey,
  type Sta,
  setUplinkPriority,
  type TxnBody,
  type UplinkPriority,
  type WiFiSummary,
} from '../api/gen';
import { fetchUplinkMAC } from '../api/wifi';
import { dashboardEvents } from '../dashboard-events.svelte';
import { moveUplink, UPLINKS, type Uplink } from '../failover';
import { createFailoverControl } from '../failover-control.svelte';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView, type QueryView } from '../query';
import { internetByUplink, topologyModel } from '../topology';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import { motion } from '../ui/motion';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import {
  fetchUplinkPriority,
  sameUplinkOrder,
  uplinkPriorityRefusal,
  uplinkPriorityRolledBack,
} from '../uplink-priority';
import {
  foreignStas,
  managedSta,
  type RowInput,
  type UplinkRow,
  usbRow,
  wanRow,
  wifiRow,
} from '../uplink-rows';
import { createUsbTetherControl } from '../usbtether-control.svelte';
import FailoverRow from './FailoverRow.svelte';
import USBTetherDialog from './USBTetherDialog.svelte';
import WANDialog from './WANDialog.svelte';
import WiFiMACDialog from './WiFiMACDialog.svelte';
import WiFiStaStatus from './WiFiStaStatus.svelte';

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;

// Every way online in one list, in the order the router prefers them: state and everyday action on the
// row, what is set once behind its settings button. The WiFi transaction belongs to the page (joins share it);
// order, failover, USB and WAN belong to this card, so a closed dialog keeps its Keep or Roll back.
let {
  wifi,
  wifiBusy = false,
  disconnect,
  connect,
  applyWifi,
}: {
  wifi: QueryView<WiFiSummary>;
  wifiBusy?: boolean;
  disconnect: (sta: Sta) => void;
  connect: () => void;
  applyWifi: (label: string, send: Send) => Promise<boolean>;
} = $props();

const prio = apiQuery(() => getGetUplinkPriorityQueryKey(), fetchUplinkPriority);
const mac = apiQuery(() => getGetWiFiUplinkMacQueryKey(), fetchUplinkMAC);
// Draft priority list; undefined follows the saved order.
let draft = $state<Uplink[]>();
const saved = $derived((prio.data?.order ?? UPLINKS) as Uplink[]);
const order = $derived(draft ?? saved);
const dirty = $derived(!sameUplinkOrder(order, saved));

const txn = createGuardedTxn(
  async (settled) => {
    const applied = draft;
    await invalidate(getGetUplinkPriorityQueryKey(), getGetFailoverQueryKey());
    // After the reread, or the rows would jump back to the old order for a moment.
    if (settled && draft === applied) draft = undefined;
  },
  {
    submit: (_input, signal) =>
      setUplinkPriority({ order: order as UplinkPriority['order'] }, { signal }),
    refusal: uplinkPriorityRefusal,
    confirmed: m.uplink_priority_confirmed,
    rolledBack: uplinkPriorityRolledBack,
    rollbackFailed: m.uplink_priority_rollback_failed,
  },
);
attachGuardedTxn('uplink-priority', txn, m.uplink_priority_applying);

const confirm = createConfirm();
const labels: Record<Uplink, () => string> = {
  wan: m.uplink_priority_wan,
  wwan: m.uplink_priority_wwan,
  usbtether: m.uplink_priority_usb,
};
const icons = { wan: Cable, wwan: Wifi, usbtether: Smartphone };
const settings: Record<Uplink, () => string> = {
  wan: m.uplink_menu_wan,
  wwan: m.uplink_menu_mac,
  usbtether: m.uplink_menu_usb,
};
const failover = createFailoverControl({
  rank: () => prio.data && saved,
  label: (uplink) => labels[uplink](),
  confirm,
});
const usb = createUsbTetherControl(confirm);
const busy = $derived(txn.busy || failover.busy);
let dialog = $state<Uplink>();
function show(uplink: Uplink, open: boolean) {
  if (open) dialog ??= uplink;
  else if (dialog === uplink) dialog = undefined;
}

const uplinks = $derived(dashboardEvents.uplinks);
const connectivity = $derived(dashboardEvents.connectivity);
const sources = $derived(
  topologyModel({ uplinks: uplinks.data, connectivity: connectivity.data }).sources,
);
// Address, state and route come from the dashboard stream: one note above the list when it is old.
const failedStream = $derived(
  [uplinks, connectivity].find((it) => it.status.state === 'error' && it.data !== undefined),
);
const stale = $derived(failedStream !== undefined);
const rows = $derived.by((): Record<Uplink, UplinkRow> => {
  const input = (name: Uplink): RowInput => ({
    state: sources.find((s) => s.name === name)?.state ?? 'unknown',
    live: uplinks.data?.uplinks.find((u) => u.name === name),
    // Old failover data (its row says so) proves nothing about the internet either.
    stale: stale || failover.query.isError,
    // Below a tunnel the carrying uplink can stay unknown.
    routeKnown:
      connectivity.data !== undefined &&
      (connectivity.data.uplink_interface !== null || connectivity.data.active_interface === null),
    failover: failover.data,
    internet: internetByUplink(connectivity.data),
  });
  return {
    wan: wanRow(input('wan')),
    wwan: wifiRow({ ...input('wwan'), wifi: wifi.data, mac: mac.data, busy: wifiBusy }),
    usbtether: usbRow({ ...input('usbtether'), usb: usb.data, busy: usb.busy }),
  };
});

// The WiFi status and the saved uplinks ("In use") are read once; a link that came, went or changed networks makes it old.
let lastLink: string | undefined;
$effect(() => {
  const live = uplinks.data?.uplinks.find((u) => u.name === 'wwan');
  if (!live) return;
  const link = `${live.up} ${live.ssid ?? ''}`;
  if (lastLink !== undefined && lastLink !== link)
    void invalidate(getGetWiFiQueryKey(), getGetWiFiProfilesQueryKey());
  lastLink = link;
});
const others = $derived(foreignStas(wifi.data));

let listElement = $state<HTMLElement>();
// The row element moves in the page and drops the keyboard focus, so it is put back: on the same
// arrow, or on the other one when the row reached an end.
async function move(uplink: Uplink, index: number, step: -1 | 1) {
  draft = moveUplink(order, index, step);
  await tick();
  const [up, down] =
    listElement?.querySelectorAll<HTMLElement>(`[data-uplink=${uplink}] button[data-move]`) ?? [];
  const [same, other] = step < 0 ? [up, down] : [down, up];
  (same?.hasAttribute('disabled') ? other : same)?.focus();
}

async function apply() {
  const ok = await confirm.ask({
    title: m.uplink_priority_confirm_title(),
    description: m.uplink_priority_confirm_help({
      order: order.map((u) => labels[u]()).join(' → '),
    }),
    action: m.uplink_priority_apply(),
  });
  if (ok) void txn.run();
}

function act(action: NonNullable<UplinkRow['action']>) {
  const sta = managedSta(wifi.data);
  const phone = usb.data?.links[0];
  if (action === 'connect') connect();
  else if (action === 'disconnect') sta && disconnect(sta);
  else if (action === 'use') phone && void usb.change(true, phone.name, phone.kind);
  else if (action === 'stop') void usb.change(false);
  else dialog = 'usbtether';
}
const actionLabel: Record<NonNullable<UplinkRow['action']>, () => string> = {
  connect: m.uplink_action_connect,
  disconnect: m.wifi_disconnect_action,
  use: m.usbtether_enable,
  stop: m.uplink_action_stop,
  setup: m.uplink_card_setup,
  choose: m.uplink_action_choose,
};
</script>

<!-- A read that failed on its own marks only its row. -->
{#snippet failed(query: QueryView<unknown>)}
  {#if query.isError}<LoadState {...loadView(query)}><span></span></LoadState>{/if}
{/snippet}

<Section title={m.uplinks_title()} description={m.uplinks_help()} footerOpen={!busy && (dirty || failover.canApply)}>
  {#if failedStream}
    <LoadState status={failedStream.status} retry={failedStream.retry} stale><span></span></LoadState>
  {/if}
  <!-- Without the saved order the rows still work; they have no number and cannot be moved. -->
  {#if prio.isPending || prio.isError}<LoadState {...loadView(prio)}><span></span></LoadState>{/if}
  {#if !prio.isPending}
      <ol bind:this={listElement} aria-label={m.uplinks_title()}>
        {#each order as uplink, i (uplink)}
          {@const row = rows[uplink]}
          {@const inUse = row.status?.kind === 'ok' || (row.status?.kind === 'warn' && sources.find((s) => s.name === uplink)?.state === 'active')}
          {@const locked = uplink === 'wwan' ? wifiBusy : usb.busy}
          <li animate:flip={motion()} data-uplink={uplink} class="-mx-2 flex items-center gap-2 rounded-md px-2 {inUse ? 'bg-muted' : ''}">
            {#if prio.data}
              <!-- Touch: 28 px arrows, each enlarged by 8 px a side to 44 px; the gap keeps the two apart. -->
              <div class="-ml-1 flex shrink-0 flex-col pointer-coarse:gap-4">
                <Button data-move variant="ghost" size="icon-xs" class="pointer-coarse:size-7" type="button" disabled={i === 0 || busy} aria-label={m.uplink_move_up({ uplink: labels[uplink]() })} onclick={() => move(uplink, i, -1)}><ArrowUp aria-hidden="true" /></Button>
                <Button data-move variant="ghost" size="icon-xs" class="pointer-coarse:size-7" type="button" disabled={i === order.length - 1 || busy} aria-label={m.uplink_move_down({ uplink: labels[uplink]() })} onclick={() => move(uplink, i, 1)}><ArrowDown aria-hidden="true" /></Button>
              </div>
            {/if}
            <SettingsRow icon={icons[uplink]} label={prio.data ? `${i + 1}. ${row.label}` : row.label} description={row.description}>
              {#snippet below()}
                {#if uplink === 'wwan'}{@render failed(wifi)}{:else if uplink === 'usbtether'}{@render failed(usb.query)}{/if}
              {/snippet}
              {#snippet control()}
                {#if row.status}<Status kind={row.status.kind}>{row.status.text}</Status>{/if}
                {#if row.action}
                  {@const action = row.action}
                  <!-- Its own ground: the tint of the active row would swallow the outline. -->
                  <Button variant="outline" size="sm" class={inUse ? 'bg-background dark:bg-background' : ''} type="button" disabled={locked} onclick={() => act(action)}>{actionLabel[action]()}</Button>
                {/if}
                <Tooltip.Provider>
                  <Tooltip.Root>
                    <Tooltip.Trigger>
                      {#snippet child({ props })}
                        <Button {...props} variant="ghost" size="icon-sm" type="button" aria-haspopup="dialog" aria-label={settings[uplink]()}
                          onclick={() => { dialog = uplink; }}><Settings2 aria-hidden="true" size={16} /></Button>
                      {/snippet}
                    </Tooltip.Trigger>
                    <Tooltip.Content>{settings[uplink]()}</Tooltip.Content>
                  </Tooltip.Root>
                </Tooltip.Provider>
              {/snippet}
            </SettingsRow>
          </li>
        {/each}
      </ol>
  {/if}
  {#if others.length > 0}
    <div class="border-t border-border pt-4">
      {#each others as sta (sta.section)}
        <SettingsRow label={sta.ssid} description={m.uplink_row_foreign()}>
          {#snippet control()}<WiFiStaStatus associated={sta.associated} />{/snippet}
        </SettingsRow>
      {/each}
    </div>
  {/if}
  <FailoverRow control={failover} {order} label={(uplink) => labels[uplink]()} {busy} />
  {#snippet footer()}
    <!-- The order goes first: failover uses the saved one. -->
    {#if dirty}
      <Button variant="outline" type="button" onclick={() => { draft = undefined; }}>{m.dialog_cancel()}</Button>
      <Button type="button" onclick={apply}>{m.uplink_priority_apply()}</Button>
    {:else}
      <Button type="button" disabled={failover.selected.length < 2} onclick={() => failover.apply()}>{failover.dirty ? m.failover_apply() : m.failover_retry()}</Button>
    {/if}
  {/snippet}
</Section>

<!-- A refused change opens its dialog again, but never in place of another one. -->
<WANDialog bind:open={() => dialog === 'wan', (open) => show('wan', open)} />
<WiFiMACDialog bind:open={() => dialog === 'wwan', (open) => show('wwan', open)}
  policy={mac} busy={wifiBusy} apply={applyWifi} />
<USBTetherDialog bind:open={() => dialog === 'usbtether', (open) => show('usbtether', open)} {usb} />
<ConfirmDialog {confirm} />
