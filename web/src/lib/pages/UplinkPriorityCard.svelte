<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import { setUplinkPriority, type UplinkPriority } from '../api/gen';
import {
  getFailoverQueryKey,
  getUplinkPriorityQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { moveUplink, UPLINKS, type Uplink } from '../failover';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import { transactionToast } from '../ui/transaction-toast.svelte';
import {
  fetchUplinkPriority,
  sameUplinkOrder,
  uplinkPriorityRefusal,
  uplinkPriorityRolledBack,
} from '../uplink-priority';
import { controlPhase, createTunnelControl } from '../vpn-tunnel.svelte';

const prio = apiQuery(() => getUplinkPriorityQueryKey(), fetchUplinkPriority);
// Draft priority list; undefined follows the saved order.
let draft = $state<Uplink[]>();
const saved = $derived((prio.data?.order ?? UPLINKS) as Uplink[]);
const order = $derived(draft ?? saved);
const dirty = $derived(!sameUplinkOrder(order, saved));

const txn = createTunnelControl(
  async () => {
    draft = undefined;
    await Promise.all([invalidate(getUplinkPriorityQueryKey()), invalidate(getFailoverQueryKey())]);
  },
  {
    submit: (_enabled, signal) =>
      setUplinkPriority({ body: { order: order as UplinkPriority['order'] }, signal }),
    refusal: uplinkPriorityRefusal,
    confirmed: m.uplink_priority_confirmed,
    rolledBack: uplinkPriorityRolledBack,
    rollbackFailed: m.uplink_priority_rollback_failed,
  },
);

transactionToast(
  'uplink-priority',
  () => controlPhase(txn, m.uplink_priority_applying()),
  (ok) => void txn.settle(ok),
);

const confirm = createConfirm();
onDestroy(() => {
  txn.stop();
});

const labels: Record<Uplink, () => string> = {
  wan: m.uplink_priority_wan,
  wwan: m.uplink_priority_wwan,
  usbtether: m.uplink_priority_usb,
};

async function apply() {
  const ok = await confirm.ask({
    title: m.uplink_priority_confirm_title(),
    description: m.uplink_priority_confirm_help({
      order: order.map((u) => labels[u]()).join(' → '),
    }),
    action: m.uplink_priority_apply(),
  });
  if (ok) void txn.set(true);
}
</script>

<Section title={m.uplink_priority_title()} description={m.uplink_priority_help()}>
  {#snippet actions()}
    {#if prio.data && !txn.busy}
      <Button variant="outline" size="sm" type="button" disabled={!dirty} onclick={apply}>{m.uplink_priority_apply()}</Button>
    {/if}
  {/snippet}
  <LoadState {...loadView(prio)}>
    {#if prio.data}
      <ol>
        {#each order as uplink, i (uplink)}
          <li>
            <SettingsRow label={`${i + 1}. ${labels[uplink]()}`}>
              {#snippet control()}
                <Button variant="ghost" size="icon" type="button" disabled={i === 0 || txn.busy} aria-label={m.failover_move_up({ uplink: labels[uplink]() })} onclick={() => (draft = moveUplink(order, i, -1))}><ArrowUp aria-hidden="true" size={16} /></Button>
                <Button variant="ghost" size="icon" type="button" disabled={i === order.length - 1 || txn.busy} aria-label={m.failover_move_down({ uplink: labels[uplink]() })} onclick={() => (draft = moveUplink(order, i, 1))}><ArrowDown aria-hidden="true" size={16} /></Button>
              {/snippet}
            </SettingsRow>
          </li>
        {/each}
      </ol>
    {/if}
  </LoadState>
</Section>

<ConfirmDialog {confirm} />
