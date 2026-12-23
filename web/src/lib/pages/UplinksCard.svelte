<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import Cable from '@lucide/svelte/icons/cable';
import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
import Settings2 from '@lucide/svelte/icons/settings-2';
import Smartphone from '@lucide/svelte/icons/smartphone';
import Wifi from '@lucide/svelte/icons/wifi';
import { flip } from 'svelte/animate';
import Button from '#lib/components/ui/button/button.svelte';
import * as DropdownMenu from '#lib/components/ui/dropdown-menu';
import {
  getGetFailoverQueryKey,
  getGetUplinkPriorityQueryKey,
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
import { topologyModel } from '../topology';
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
// row, what is set once behind its menu. The WiFi transaction belongs to the page (joins share it);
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
  applyWifi: (label: string, send: Send) => void;
} = $props();

const prio = apiQuery(() => getGetUplinkPriorityQueryKey(), fetchUplinkPriority);
const mac = apiQuery(() => getGetWiFiUplinkMacQueryKey(), fetchUplinkMAC);
// Draft priority list; undefined follows the saved order.
let draft = $state<Uplink[]>();
const saved = $derived((prio.data?.order ?? UPLINKS) as Uplink[]);
const order = $derived(draft ?? saved);
const dirty = $derived(!sameUplinkOrder(order, saved));

const txn = createGuardedTxn(
  async () => {
    draft = undefined;
    await Promise.all([
      invalidate(getGetUplinkPriorityQueryKey()),
      invalidate(getGetFailoverQueryKey()),
    ]);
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
  rank: () => saved,
  label: (uplink) => labels[uplink](),
  confirm,
});
const usb = createUsbTetherControl(confirm);
const busy = $derived(txn.busy || failover.busy);
let dialog = $state<Uplink>();

const uplinks = $derived(dashboardEvents.uplinks);
const connectivity = $derived(dashboardEvents.connectivity);
const sources = $derived(
  topologyModel({ uplinks: uplinks.data, connectivity: connectivity.data }).sources,
);
const rows = $derived.by((): Record<Uplink, UplinkRow> => {
  const input = (name: Uplink): RowInput => ({
    state: sources.find((s) => s.name === name)?.state ?? 'unknown',
    live: uplinks.data?.uplinks.find((u) => u.name === name),
    stale: uplinks.status.state === 'error',
    routeKnown: connectivity.data !== undefined,
    failover: failover.data,
  });
  return {
    wan: wanRow(input('wan')),
    wwan: wifiRow({ ...input('wwan'), wifi: wifi.data, mac: mac.data, busy: wifiBusy }),
    usbtether: usbRow({ ...input('usbtether'), usb: usb.data }),
  };
});
const others = $derived(foreignStas(wifi.data));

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
  <LoadState {...loadView(prio)}>
    {#if prio.data}
      <ol aria-label={m.uplinks_title()}>
        {#each order as uplink, i (uplink)}
          {@const row = rows[uplink]}
          {@const locked = uplink === 'wwan' ? wifiBusy : usb.busy}
          <li animate:flip={motion()} data-uplink={uplink}>
            <SettingsRow icon={icons[uplink]} label={`${i + 1}. ${row.label}`} description={row.description}>
              {#snippet below()}
                {#if uplink === 'wwan'}{@render failed(wifi)}{:else if uplink === 'usbtether'}{@render failed(usb.query)}{/if}
              {/snippet}
              {#snippet control()}
                {#if row.status}<Status kind={row.status.kind}>{row.status.text}</Status>{/if}
                {#if row.action}
                  {@const action = row.action}
                  <Button variant="outline" size="sm" type="button" disabled={locked} onclick={() => act(action)}>{actionLabel[action]()}</Button>
                {/if}
                <DropdownMenu.Root>
                  <DropdownMenu.Trigger>
                    {#snippet child({ props })}
                      <Button {...props} variant="ghost" size="icon-sm" aria-label={m.table_row_menu({ name: labels[uplink]() })}>
                        <EllipsisVertical aria-hidden="true" size={16} />
                      </Button>
                    {/snippet}
                  </DropdownMenu.Trigger>
                  <DropdownMenu.Content align="end" class="w-auto">
                    <DropdownMenu.Item disabled={i === 0 || busy} onSelect={() => { draft = moveUplink(order, i, -1); }}><ArrowUp aria-hidden="true" />{m.wifi_saved_move_up()}</DropdownMenu.Item>
                    <DropdownMenu.Item disabled={i === order.length - 1 || busy} onSelect={() => { draft = moveUplink(order, i, 1); }}><ArrowDown aria-hidden="true" />{m.wifi_saved_move_down()}</DropdownMenu.Item>
                    <DropdownMenu.Separator />
                    <DropdownMenu.Item onSelect={() => { dialog = uplink; }}><Settings2 aria-hidden="true" />{settings[uplink]()}</DropdownMenu.Item>
                  </DropdownMenu.Content>
                </DropdownMenu.Root>
              {/snippet}
            </SettingsRow>
          </li>
        {/each}
      </ol>
    {/if}
  </LoadState>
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

<WANDialog bind:open={() => dialog === 'wan', (open) => { dialog = open ? 'wan' : undefined; }} />
<WiFiMACDialog bind:open={() => dialog === 'wwan', (open) => { dialog = open ? 'wwan' : undefined; }}
  policy={mac} busy={wifiBusy} apply={applyWifi} />
<USBTetherDialog bind:open={() => dialog === 'usbtether', (open) => { dialog = open ? 'usbtether' : undefined; }} {usb} />
<ConfirmDialog {confirm} />
