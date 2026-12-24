<script lang="ts">
import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
import Laptop from '@lucide/svelte/icons/laptop';
import Network from '@lucide/svelte/icons/network';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Unplug from '@lucide/svelte/icons/unplug';
import Wifi from '@lucide/svelte/icons/wifi';
import Badge from '#lib/components/ui/badge/badge.svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as DropdownMenu from '#lib/components/ui/dropdown-menu';
import * as Table from '#lib/components/ui/table';
import {
  blockRefusal,
  clientName,
  fetchClients,
  fetchReservations,
  kick,
  type LanClient,
  type Reservation,
  runClientEdit,
  unreserve,
} from '../api/clients';
import { getListClientsQueryKey, getListReservationsQueryKey, setClientBlocked } from '../api/gen';
import { wake } from '../api/wol';
import { createRateTracker } from '../client-rates';
import type { ClientEdit } from '../clients';
import { clientSummary, connectionLabel } from '../clients';
import { formatBitRate, formatBytes } from '../format';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import ClientEditDialog from './ClientEditDialog.svelte';

const withRates = createRateTracker();
const list = apiQuery(
  () => getListClientsQueryKey(),
  async (signal) => withRates(await fetchClients(signal), performance.now()),
  10000,
);
const reservations = apiQuery(() => getListReservationsQueryKey(), fetchReservations);
const confirm = createConfirm();
let editing = $state<LanClient>();
// The client the guarded block toggle acts on; set before each request, which `block.busy` serialises.
let target = $state<LanClient>();

function refresh() {
  void invalidate(getListClientsQueryKey(), getListReservationsQueryKey());
}

const kickMutation = apiMutation({
  fn: ({ mac }: { mac: string; name: string }) => kick(mac),
  success: (_data, { name }) => m.clients_kicked({ name }),
  invalidate: [getListClientsQueryKey(), getListReservationsQueryKey()],
  invalidateOnError: true,
});

// Wake-on-LAN sends one packet and changes nothing: no confirm, no refresh.
const wakeMutation = apiMutation({
  fn: ({ mac }: { mac: string; name: string }) => wake(mac),
  success: (data, { name }) =>
    m.wol_sent({ target: name, interfaces: data.wake.interfaces.join(', ') }),
});

const unreserveMutation = apiMutation({
  fn: (r: Reservation) => unreserve(r.mac),
  success: () => m.clients_reservation_removed(),
  invalidate: [getListClientsQueryKey(), getListReservationsQueryKey()],
  invalidateOnError: true,
});

const busy = $derived(
  kickMutation.isPending || wakeMutation.isPending || unreserveMutation.isPending,
);

const block = createGuardedTxn<boolean>(refresh, {
  submit: (blocked, signal) => setClientBlocked(target?.mac ?? '', { blocked }, { signal }),
  refusal: blockRefusal,
  confirmed: m.clients_block_confirmed,
  rolledBack: m.clients_block_rolled_back,
  rollbackFailed: m.clients_block_rollback_failed,
  failed: m.clients_err_failed,
  unknown: m.clients_err_failed,
});
attachGuardedTxn('client-block', block, m.clients_blocking);

// Reserved devices the list above does not show; the others carry a mark and a menu item there.
const unlisted = $derived.by(() => {
  const listed = new Set(list.data?.clients.map((c) => c.mac));
  return list.isPending ? [] : (reservations.data?.filter((r) => !listed.has(r.mac)) ?? []);
});
const reservationFor = (mac: string) => reservations.data?.find((r) => r.mac === mac);
// The host name of a reservation names a device that has not told its own.
const nameOf = (c: LanClient) =>
  c.alias || c.hostname || reservationFor(c.mac)?.name || clientName(c);

function reservationName(r: Reservation): string {
  const known = list.data?.clients.find((c) => c.mac === r.mac);
  return r.name || (known ? nameOf(known) : r.mac);
}

async function toggleBlock(c: LanClient) {
  const name = nameOf(c);
  const ok = await confirm.ask(
    c.blocked
      ? {
          title: m.clients_unblock_title({ name }),
          description: m.clients_unblock_body(),
          action: m.clients_unblock(),
        }
      : {
          title: m.clients_block_title({ name }),
          description: m.clients_block_body(),
          action: m.clients_block(),
          tone: 'danger',
        },
  );
  if (!ok || block.busy) return;
  target = c;
  void block.run(!c.blocked);
}

async function disconnect(c: LanClient) {
  if (busy) return;
  const name = nameOf(c);
  const ok = await confirm.ask({
    title: m.clients_kick_title({ name }),
    description: m.clients_kick_body(),
    action: m.clients_kick(),
    tone: 'danger',
  });
  if (ok) kickMutation.mutate({ mac: c.mac, name });
}

function wakeUp(mac: string, name: string) {
  if (busy) return;
  wakeMutation.mutate({ mac, name });
}

async function save(edit: ClientEdit): Promise<string | undefined> {
  const error = await runClientEdit(edit);
  refresh();
  if (!error) notify.success(m.clients_saved());
  return error;
}

async function removeReservation(r: Reservation) {
  if (busy) return;
  const name = reservationName(r);
  const ok = await confirm.ask({
    title: m.clients_reservation_remove_title({ name }),
    description: m.clients_reservation_remove_body(),
    action: m.clients_reservation_remove(),
    tone: 'danger',
  });
  if (ok) unreserveMutation.mutate(r);
}
</script>

{#snippet connection(c: LanClient)}
  {@const Icon = c.connection === 'wifi' ? Wifi : c.connection === 'lan' ? Network : Unplug}
  <div class="flex items-center gap-2 {c.connection === 'offline' ? 'text-muted-foreground' : ''}">
    <Icon aria-hidden="true" size={16} class="shrink-0 text-muted-foreground" />
    <span>
      {connectionLabel(c)}
      {#if c.ssid}<span class="block text-xs text-muted-foreground wrap-anywhere">{m.clients_on_ssid({ ssid: c.ssid })}</span>{/if}
    </span>
  </div>
{/snippet}

<!-- What it moves now, then the total since it joined. Only an AP counts per device. -->
{#snippet traffic(c: LanClient)}
  {@const rate = list.data?.rates?.[c.mac]}
  {#if c.down_bytes !== undefined && c.up_bytes !== undefined}
    <div class="tabular-nums {list.isError ? 'opacity-60' : ''}">
      {#if rate}<span class="block"><span class="whitespace-nowrap">↓ {formatBitRate(rate.down)}</span> · <span class="whitespace-nowrap">↑ {formatBitRate(rate.up)}</span></span>
      {:else if !list.isError}<span class="block text-muted-foreground">{m.clients_measuring()}</span>{/if}
      <span class="block text-xs text-muted-foreground">{m.clients_total({ down: formatBytes(c.down_bytes), up: formatBytes(c.up_bytes) })}</span>
    </div>
  {/if}
{/snippet}

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_clients()} description={m.clients_intro()} />
  <Section title={m.clients_devices_title()} info={m.clients_traffic_info()} description={list.data && clientSummary(list.data)}>
    <LoadState {...loadView(list)}>
      {#if list.data?.partial}
        <p role="note"><Status kind="warn">{m.clients_partial()}</Status></p>
      {/if}
      {#if list.data?.clients.length === 0}
        <EmptyState icon={Laptop} title={m.clients_empty()} />
      {:else if list.data}
        <Table.Root aria-label={m.clients_title()}>
          <Table.Header class="max-sm:hidden">
            <Table.Row>
              <Table.Head>{m.clients_device()}</Table.Head>
              <Table.Head class="max-sm:hidden">{m.clients_connection()}</Table.Head>
              <Table.Head class="max-sm:hidden">{m.clients_traffic()}</Table.Head>
              <Table.Head class="max-md:hidden">{m.clients_address()}</Table.Head>
              <Table.Head class="w-28"><span class="sr-only">{m.table_actions()}</span></Table.Head>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {#each list.data.clients as c (c.mac)}
              {@const reservation = reservationFor(c.mac)}
              <Table.Row>
                <Table.Cell class="whitespace-normal">
                  <div class="flex flex-wrap items-center gap-2">
                    {#if nameOf(c) !== c.mac}
                      <span class="min-w-0 font-medium wrap-anywhere">{nameOf(c)}</span>
                    {:else}
                      <span class="text-muted-foreground">{m.clients_unknown()}</span>
                    {/if}
                    {#if c.caller}<Badge variant="outline">{m.clients_this_device()}</Badge>{/if}
                    {#if c.reserved}<Badge variant="outline" class="max-md:hidden">{m.clients_reserved()}</Badge>{/if}
                    {#if c.blocked}<Status kind="neutral">{m.clients_blocked()}</Status>{/if}
                  </div>
                  <div class="font-mono text-xs text-muted-foreground md:hidden">{c.ip ?? c.mac}{#if c.reserved}<span class="ml-1.5 font-sans">· {m.clients_reserved()}</span>{/if}</div>
                  <div class="mt-1 grid gap-1 sm:hidden">{@render connection(c)}{@render traffic(c)}</div>
                </Table.Cell>
                <Table.Cell class="whitespace-normal max-sm:hidden">
                  {@render connection(c)}
                </Table.Cell>
                <Table.Cell class="max-sm:hidden">
                  {#if c.down_bytes === undefined}<span class="text-muted-foreground">{c.connection === 'lan' ? m.clients_not_measured() : '–'}</span>{/if}
                  {@render traffic(c)}
                </Table.Cell>
                <Table.Cell class="font-mono text-xs text-muted-foreground max-md:hidden">
                  {#if c.ip}<span class="block">{c.ip}</span>{/if}<span class="block">{c.mac}</span>
                </Table.Cell>
                <Table.Cell class="text-right whitespace-nowrap">
                  <div class="flex items-center justify-end gap-1">
                  {#if c.blocked}
                    <Button variant="outline" size="sm" type="button" disabled={busy || block.busy}
                      onclick={() => toggleBlock(c)}>{m.clients_unblock()}</Button>
                  {/if}
                  <DropdownMenu.Root>
                    <DropdownMenu.Trigger>
                      {#snippet child({ props })}
                        <Button {...props} variant="ghost" size="icon" disabled={busy}
                          aria-label={m.table_row_menu({ name: nameOf(c) })}>
                          <EllipsisVertical aria-hidden="true" size={16} />
                        </Button>
                      {/snippet}
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Content align="end">
                      <DropdownMenu.Item onSelect={() => { editing = c; }}>{m.clients_edit()}</DropdownMenu.Item>
                      {#if c.connection === 'offline'}
                        <DropdownMenu.Item onSelect={() => wakeUp(c.mac, nameOf(c))}>{m.clients_wake()}</DropdownMenu.Item>
                      {/if}
                      {#if c.reserved && reservation}
                        <DropdownMenu.Item onSelect={() => removeReservation(reservation)}>{m.clients_reservation_unreserve()}</DropdownMenu.Item>
                      {/if}
                      <!-- The router refuses both for the device you are using. -->
                      {#if !c.caller && (c.connection === 'wifi' || !c.blocked)}<DropdownMenu.Separator />{/if}
                      {#if c.connection === 'wifi' && !c.caller}
                        <DropdownMenu.Item variant="destructive" onSelect={() => disconnect(c)}>{m.clients_kick()}</DropdownMenu.Item>
                      {/if}
                      {#if !c.blocked && !c.caller}
                        <DropdownMenu.Item variant="destructive" disabled={block.busy} onSelect={() => toggleBlock(c)}>{m.clients_block()}</DropdownMenu.Item>
                      {/if}
                    </DropdownMenu.Content>
                  </DropdownMenu.Root>
                  </div>
                </Table.Cell>
              </Table.Row>
            {/each}
          </Table.Body>
        </Table.Root>
      {/if}
    </LoadState>
  </Section>

  {#if unlisted.length > 0 || reservations.isError}
  <Section title={list.data ? m.clients_reservations() : m.clients_reservations_all()} description={list.data ? m.clients_reservations_intro() : undefined}>
    <LoadState {...loadView(reservations)}>
      {#if reservations.data}
        <Table.Root aria-label={m.clients_reservations()}>
          <Table.Header>
            <Table.Row>
              <Table.Head>{m.clients_device()}</Table.Head>
              <Table.Head>{m.clients_address()}</Table.Head>
              <Table.Head class="w-28"><span class="sr-only">{m.table_actions()}</span></Table.Head>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {#each unlisted as r (r.mac)}
              <Table.Row>
                <Table.Cell class="font-medium break-all whitespace-normal">{reservationName(r)}</Table.Cell>
                <Table.Cell class="font-mono text-xs text-muted-foreground">{#if r.ip}<span class="block">{r.ip}</span>{/if}<span class="block">{r.mac}</span></Table.Cell>
                <Table.Cell class="text-right whitespace-nowrap">
                  <Button variant="outline" size="sm" type="button" disabled={busy}
                    aria-label={m.clients_wake_name({ name: reservationName(r) })}
                    onclick={() => wakeUp(r.mac, reservationName(r))}>{m.clients_wake()}</Button>
                  <Button variant="ghost" size="icon" type="button" disabled={busy}
                    aria-label={m.clients_reservation_remove_name({ name: reservationName(r) })}
                    onclick={() => removeReservation(r)}><Trash2 aria-hidden="true" size={16} /></Button>
                </Table.Cell>
              </Table.Row>
            {/each}
          </Table.Body>
        </Table.Root>
      {/if}
    </LoadState>
  </Section>
  {/if}
</div>

{#if editing}
  <ClientEditDialog client={editing} reservation={reservationFor(editing.mac)} {save}
    close={() => { editing = undefined; }} />
{/if}

<ConfirmDialog {confirm} />
