<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import { tick } from 'svelte';
import { flip } from 'svelte/animate';
import Button from '#lib/components/ui/button/button.svelte';
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import * as Table from '#lib/components/ui/table';
import {
  getGetFailoverQueryKey,
  getGetUplinkPriorityQueryKey,
  setUplinkPriority,
  type UplinkPriority,
} from '../api/gen';
import { moveUplink, toggleUplink, UPLINKS, type Uplink, warningText } from '../failover';
import { createFailoverControl } from '../failover-control.svelte';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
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

// One list for both questions: which uplink wins, and which ones failover may move to.
const prio = apiQuery(() => getGetUplinkPriorityQueryKey(), fetchUplinkPriority);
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
const failover = createFailoverControl({
  rank: () => saved,
  label: (uplink) => labels[uplink](),
  confirm,
});
const busy = $derived(txn.busy || failover.busy);

let body = $state<HTMLElement | null>(null);

// The row element moves in the page and drops the keyboard focus, so it is put back: on the same
// arrow, or on the other one where the row reached the end.
async function move(uplink: Uplink, index: number, step: -1 | 1) {
  draft = moveUplink(order, index, step);
  await tick();
  const [up, down] =
    body?.querySelectorAll<HTMLElement>(`[data-uplink=${uplink}] button[data-move]`) ?? [];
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
</script>

<Section title={m.uplink_priority_title()} description={m.uplink_priority_help()} footerOpen={!busy && (dirty || failover.canApply)}>
  <LoadState {...loadView(prio)}>
    {#if prio.data}
      <Table.Root aria-label={m.uplink_priority_title()}>
        <Table.Header>
          <Table.Row>
            <Table.Head>{m.uplink_priority_uplink()}</Table.Head>
            <Table.Head class="w-20 text-center">{#if failover.data}{m.failover_title()}{/if}</Table.Head>
            <Table.Head class="w-20"><span class="sr-only">{m.uplink_priority_order()}</span></Table.Head>
          </Table.Row>
        </Table.Header>
        <tbody bind:this={body}>
          {#each order as uplink, i (uplink)}
            {@const used = failover.selected.includes(uplink)}
            {@const live = failover.data?.states.find((it) => it.name === uplink)}
            <tr animate:flip={motion()} data-uplink={uplink} class="border-b border-border last:border-b-0">
              <Table.Cell>
                <span class="flex flex-wrap items-center gap-x-3">
                  <span class="font-medium">{i + 1}. {labels[uplink]()}</span>
                  {#if failover.on && used}<Status kind={live?.up ? 'ok' : 'neutral'}>{live?.up ? m.failover_up() : m.failover_down()}</Status>{/if}
                </span>
              </Table.Cell>
              <Table.Cell class="text-center">
                {#if failover.data}
                  <Checkbox id="failover-{uplink}" class="mx-auto" checked={used} disabled={busy} aria-label={m.failover_use({ uplink: labels[uplink]() })}
                    onCheckedChange={() => failover.pick(toggleUplink(failover.selected, uplink))} />
                {/if}
              </Table.Cell>
              <Table.Cell class="text-right whitespace-nowrap">
                <Button data-move variant="ghost" size="icon-sm" type="button" disabled={i === 0 || busy} aria-label={m.failover_move_up({ uplink: labels[uplink]() })} onclick={() => move(uplink, i, -1)}><ArrowUp aria-hidden="true" size={16} /></Button>
                <Button data-move variant="ghost" size="icon-sm" type="button" disabled={i === order.length - 1 || busy} aria-label={m.failover_move_down({ uplink: labels[uplink]() })} onclick={() => move(uplink, i, 1)}><ArrowDown aria-hidden="true" size={16} /></Button>
              </Table.Cell>
            </tr>
          {/each}
        </tbody>
      </Table.Root>
    {/if}
  </LoadState>
  <LoadState {...loadView(failover.query)}>
    {#if failover.data}
      {@const st = failover.data}
      <div class="border-t border-border pt-4">
        <SettingsRow label={m.failover_title()} for="failover-enabled" info={m.failover_info()}
          description={st.installed ? m.failover_help() : `${m.failover_help()} ${m.failover_install_note()}`}>
          {#snippet control()}
            {#if st.blocked}
              <Status kind="warn">{m.failover_blocked()}</Status>
            {:else if st.enabled && !(st.active && st.running)}
              <Status kind="warn">{m.failover_state_not_running()}</Status>
            {/if}
            <Switch id="failover-enabled" disabled={busy || (!failover.on && failover.selected.length < 2)}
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
  {#snippet footer()}
    <!-- The order goes first: failover uses the saved one. -->
    {#if dirty}
      <Button type="button" onclick={apply}>{m.uplink_priority_apply()}</Button>
    {:else}
      <Button type="button" disabled={failover.selected.length < 2} onclick={() => failover.apply()}>{failover.dirty ? m.failover_apply() : m.failover_retry()}</Button>
    {/if}
  {/snippet}
</Section>

<ConfirmDialog {confirm} />
