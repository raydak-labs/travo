<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import Plus from '@lucide/svelte/icons/plus';
import X from '@lucide/svelte/icons/x';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import { enableFailover, getGetFailoverQueryKey } from '../api/gen';
import {
  failoverRefusal,
  failoverRolledBack,
  fetchFailover,
  moveUplink,
  stopFailover,
  toggleUplink,
  UPLINKS,
  type Uplink,
  warningText,
} from '../failover';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const fo = apiQuery(() => getGetFailoverQueryKey(), fetchFailover, 5000);
// The draft priority list; undefined follows the saved settings.
let draft = $state<Uplink[]>();
const order = $derived(draft ?? ((fo.data?.uplinks ?? []) as Uplink[]));
// An unfinished change counts as on, so turning it off again retries the cleanup.
const on = $derived(Boolean(fo.data?.enabled || fo.data?.running || fo.data?.blocked));
const txn = createGuardedTxn(
  () => {
    draft = undefined;
    return invalidate(getGetFailoverQueryKey());
  },
  {
    submit: (_input, signal) => enableFailover({ uplinks: order }, { signal }),
    refusal: failoverRefusal,
    confirmed: m.failover_confirmed,
    rolledBack: failoverRolledBack,
    rollbackFailed: m.failover_rollback_failed,
  },
);
attachGuardedTxn('failover', txn, m.failover_applying);
const confirm = createConfirm();
const request = new AbortController();
let stopping = $state(false);
onDestroy(() => {
  request.abort();
});

const labels: Record<Uplink, () => string> = {
  wan: m.uplink_priority_wan,
  wwan: m.uplink_priority_wwan,
  usbtether: m.uplink_priority_usb,
};

async function apply() {
  const ok = await confirm.ask({
    title: m.failover_enable_title(),
    description: m.failover_enable_help({ order: order.map((u) => labels[u]()).join(' → ') }),
    action: m.failover_enable(),
  });
  if (ok) void txn.run();
}

async function stop() {
  const ok = await confirm.ask({
    title: m.failover_disable_title(),
    description: m.failover_disable_help(),
    action: m.failover_disable(),
    tone: 'danger',
  });
  if (!ok || stopping) return;
  stopping = true;
  const result = await stopFailover(request.signal);
  if (request.signal.aborted) return;
  stopping = false;
  if ('error' in result) notify.error(result.error);
  else notify.success(result.message);
  await invalidate(getGetFailoverQueryKey());
}
</script>

<Section title={m.failover_title()} description={m.failover_help()} info={m.failover_info()}>
  {#snippet actions()}
    {#if fo.data}
      {@const st = fo.data}
      {#if st.blocked}
        <Status kind="warn">{m.failover_blocked()}</Status>
      {:else if st.enabled && !(st.active && st.running)}
        <Status kind="warn">{m.failover_state_not_running()}</Status>
      {/if}
      <Switch id="failover-enabled" aria-label={m.failover_title()} disabled={txn.busy || stopping || (!on && order.length < 2)}
        bind:checked={() => on, (next) => void (next ? apply() : stop())} />
    {/if}
  {/snippet}
  <LoadState {...loadView(fo)}>
    {#if fo.data}
      {@const st = fo.data}
      <ol>
        {#each order as uplink, i (uplink)}
          {@const live = st.states.find((s) => s.name === uplink)}
          <li>
          <SettingsRow label={`${i + 1}. ${labels[uplink]()}`}>
            {#snippet control()}
            {#if on}<Status kind={live?.up ? 'ok' : 'neutral'}>{live?.up ? m.failover_up() : m.failover_down()}</Status>{/if}
            <Button variant="ghost" size="icon" type="button" disabled={i === 0 || txn.busy} aria-label={m.failover_move_up({ uplink: labels[uplink]() })} onclick={() => (draft = moveUplink(order, i, -1))}><ArrowUp aria-hidden="true" size={16} /></Button>
            <Button variant="ghost" size="icon" type="button" disabled={i === order.length - 1 || txn.busy} aria-label={m.failover_move_down({ uplink: labels[uplink]() })} onclick={() => (draft = moveUplink(order, i, 1))}><ArrowDown aria-hidden="true" size={16} /></Button>
            <Button variant="ghost" size="icon" type="button" disabled={txn.busy} aria-label={`${m.failover_remove()} ${labels[uplink]()}`} onclick={() => (draft = toggleUplink(order, uplink))}><X aria-hidden="true" size={16} /></Button>
            {/snippet}
          </SettingsRow>
          </li>
        {/each}
      </ol>
      <div class="flex flex-wrap gap-2">
      {#each UPLINKS.filter((u) => !order.includes(u)) as uplink (uplink)}
        <Button variant="outline" size="sm" type="button" disabled={txn.busy} onclick={() => (draft = toggleUplink(order, uplink))}><Plus aria-hidden="true" />{m.failover_add({ uplink: labels[uplink]() })}</Button>
      {/each}
      </div>
      {#if st.warnings.length > 0}
        <ul class="flex flex-col gap-1">
          {#each st.warnings as w (w.section + w.reason)}<li><Status kind="warn">{warningText(w)}</Status></li>{/each}
        </ul>
      {/if}
      {#if !st.installed}<p class="text-muted-foreground">{m.failover_install_note()}</p>{/if}
    {/if}
  </LoadState>
  {#snippet footer()}
    {#if on && !txn.busy && fo.data && !fo.data.blocked && (draft || !(fo.data.active && fo.data.running))}
      <Button type="button" disabled={order.length < 2 || stopping} onclick={apply}>{m.failover_apply()}</Button>
    {/if}
  {/snippet}
</Section>

<ConfirmDialog {confirm} />
