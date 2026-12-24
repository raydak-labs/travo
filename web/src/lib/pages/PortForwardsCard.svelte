<script lang="ts">
import ArrowRightLeft from '@lucide/svelte/icons/arrow-right-left';
import Pencil from '@lucide/svelte/icons/pencil';
import Plus from '@lucide/svelte/icons/plus';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Button from '#lib/components/ui/button/button.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import * as Table from '#lib/components/ui/table';
import {
  addPortForward,
  deletePortForward,
  getListPortForwardsQueryKey,
  setPortForwardEnabled,
  updatePortForward,
} from '../api/gen';
import {
  editable,
  emptyForm,
  type ForwardForm,
  fetchPortForwards,
  formFrom,
  forwardRefusal,
  type PortForward,
  requestFrom,
  targetLabel,
} from '../api/port-forwards';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import PortForwardDialog from './PortForwardDialog.svelte';

const forwards = apiQuery(() => getListPortForwardsQueryKey(), fetchPortForwards);
const confirm = createConfirm();
let form = $state<ForwardForm>(emptyForm());
// The forward the dialog changes; undefined while it adds one.
let editing = $state<PortForward>();
let dialog = $state(false);

type Change =
  | { kind: 'add' }
  | { kind: 'update'; id: string; form: ForwardForm }
  | { kind: 'switch'; id: string; enabled: boolean }
  | { kind: 'remove'; id: string };

const txn = createGuardedTxn<Change>(() => invalidate(getListPortForwardsQueryKey()), {
  submit: (change, signal) => {
    submitted = change.kind;
    if (change.kind === 'add') return addPortForward(requestFrom(form), { signal });
    if (change.kind === 'remove') return deletePortForward(change.id, { signal });
    if (change.kind === 'switch') {
      return setPortForwardEnabled(change.id, { enabled: change.enabled }, { signal });
    }
    return updatePortForward(change.id, requestFrom(change.form), { signal });
  },
  refusal: forwardRefusal,
  confirmed: m.port_forwards_confirmed,
  rolledBack: m.port_forwards_rolled_back,
  rollbackFailed: m.port_forwards_rollback_failed,
  failed: m.port_forwards_failed,
  unknown: m.port_forwards_failed,
});
attachGuardedTxn('port-forwards', txn, m.port_forwards_applying);

// What was typed survives a refused or rolled-back change: the next Add or Edit of the same
// forward opens with it once.
let unsaved: string | undefined;
let submitted: Change['kind'] | undefined;
let settledID = '';
$effect(() => {
  const t = txn.transaction;
  if (!t || t.id === settledID || t.state !== 'confirmed') return;
  settledID = t.id;
  if (submitted === 'add' || submitted === 'update') unsaved = undefined;
});

function label(f: PortForward): string {
  return f.name || f.id;
}

function open(f?: PortForward) {
  if (unsaved !== (f?.id ?? '')) form = f ? formFrom(f) : emptyForm();
  unsaved = undefined;
  editing = f;
  dialog = true;
}

async function save() {
  const target = editing;
  unsaved = target?.id ?? '';
  const ok = await confirm.ask({
    title: target
      ? m.port_forwards_change_title({ name: label(target) })
      : m.port_forwards_add_title({ port: form.externalPort.trim() }),
    description:
      target && !target.enabled
        ? m.port_forwards_change_off_body()
        : m.port_forwards_add_body({ target: form.targetIP.trim() }),
    action: target ? m.port_forwards_save() : m.port_forwards_add(),
  });
  if (!ok) return;
  if (target) await txn.run({ kind: 'update', id: target.id, form });
  else await txn.run({ kind: 'add' });
  // A refused change never started: back to what was typed.
  if (txn.error && !txn.transaction) open(target);
}

async function toggle(f: PortForward) {
  if (txn.busy) return;
  const on = !f.enabled;
  const ok = await confirm.ask({
    title: on
      ? m.port_forwards_on_title({ name: label(f) })
      : m.port_forwards_off_title({ name: label(f) }),
    description: on
      ? m.port_forwards_add_body({ target: f.target_ip })
      : m.port_forwards_off_body(),
    action: on ? m.port_forwards_turn_on() : m.port_forwards_turn_off(),
  });
  if (ok) void txn.run({ kind: 'switch', id: f.id, enabled: on });
}

async function remove(f: PortForward) {
  if (txn.busy) return;
  const ok = await confirm.ask({
    title: m.port_forwards_remove_title({ name: label(f) }),
    description: m.port_forwards_remove_body(),
    action: m.port_forwards_remove(),
    tone: 'danger',
  });
  if (ok) void txn.run({ kind: 'remove', id: f.id });
}
</script>

<Section title={m.port_forwards_rules()} description={m.port_forwards_intro()} info={m.guarded_change_info()}>
  {#snippet actions()}
    <Button variant="outline" size="sm" type="button" disabled={txn.busy} onclick={() => open()}><Plus aria-hidden="true" />{m.port_forwards_add()}</Button>
  {/snippet}
  <LoadState {...loadView(forwards)}>
    {#if forwards.data}
      {#if forwards.data.length === 0}
        <EmptyState icon={ArrowRightLeft} title={m.port_forwards_empty()} text={m.port_forwards_empty_text()} />
      {:else}
        <Table.Root aria-label={m.port_forwards_title()}>
          <Table.Header class="max-sm:hidden">
            <Table.Row>
              <Table.Head>{m.port_forwards_col_name()}</Table.Head>
              <Table.Head class="max-sm:hidden">{m.port_forwards_proto()}</Table.Head>
              <Table.Head class="max-sm:hidden">{m.port_forwards_external()}</Table.Head>
              <Table.Head class="max-sm:hidden">{m.port_forwards_target_ip()}</Table.Head>
              <Table.Head class="w-12"><span class="sr-only">{m.table_actions()}</span></Table.Head>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {#each forwards.data as f (f.id)}
              <Table.Row>
                <Table.Cell class="font-medium break-all whitespace-normal">
                  {label(f)}
                  {#if !f.enabled && !f.owned}<span class="ml-2"><Status kind="neutral">{m.port_forwards_disabled()}</Status></span>{/if}
                  <span class="block font-mono text-xs font-normal text-muted-foreground sm:hidden">{f.proto} {f.external_port || '*'} → <span class="inline-block whitespace-nowrap">{targetLabel(f)}</span></span>
                  {#if !f.owned}<span class="block text-xs font-normal text-muted-foreground sm:hidden">{m.port_forwards_luci()}</span>{/if}
                </Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{f.proto}</Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{f.external_port || '*'}</Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{targetLabel(f)}</Table.Cell>
                <Table.Cell class="text-right">
                  {#if f.owned}
                    <div class="flex items-center justify-end gap-1">
                      <Switch class="mr-2" disabled={txn.busy} aria-label={m.port_forwards_switch({ name: label(f) })}
                        bind:checked={() => f.enabled, () => void toggle(f)} />
                      <!-- A protocol set in LuCI that the form cannot show stays editable there only. -->
                      {#if editable(f)}
                      <Button variant="ghost" size="icon" type="button" disabled={txn.busy}
                        aria-label={m.port_forwards_edit_name({ name: label(f) })}
                        onclick={() => open(f)}><Pencil aria-hidden="true" size={16} /></Button>
                      {/if}
                    <Button variant="ghost" size="icon" type="button" disabled={txn.busy}
                      aria-label={m.port_forwards_remove_name({ name: label(f) })}
                      onclick={() => remove(f)}><Trash2 aria-hidden="true" size={16} /></Button>
                    </div>
                  {:else}
                    <span class="text-xs text-muted-foreground max-sm:hidden">{m.port_forwards_luci()}</span>
                  {/if}
                </Table.Cell>
              </Table.Row>
            {/each}
          </Table.Body>
        </Table.Root>
      {/if}
    {/if}
  </LoadState>
</Section>

<PortForwardDialog bind:open={dialog} bind:form editing={editing !== undefined} busy={txn.busy} {save} />
<ConfirmDialog {confirm} />
