<script lang="ts">
import ArrowRightLeft from '@lucide/svelte/icons/arrow-right-left';
import Plus from '@lucide/svelte/icons/plus';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import * as Table from '#lib/components/ui/table';
import { clientName, fetchClients } from '../api/clients';
import {
  addPortForward,
  deletePortForward,
  getListClientsQueryKey,
  getListPortForwardsQueryKey,
} from '../api/gen';
import {
  emptyForm,
  type ForwardForm,
  type ForwardProto,
  fetchPortForwards,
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
import SelectField from '../ui/SelectField.svelte';
import Status from '../ui/Status.svelte';

const forwards = apiQuery(() => getListPortForwardsQueryKey(), fetchPortForwards);
// LAN clients only feed the target suggestions; the card works without them.
const lan = apiQuery(() => getListClientsQueryKey(), fetchClients);
const confirm = createConfirm();
let form = $state<ForwardForm>(emptyForm());
// The forward a guarded remove acts on; empty while adding. `txn.busy` serialises.
let removing = '';

// run(true) adds the form's forward, run(false) removes `removing`.
const txn = createGuardedTxn<boolean>(() => invalidate(getListPortForwardsQueryKey()), {
  submit: (add, signal) =>
    add ? addPortForward(requestFrom(form), { signal }) : deletePortForward(removing, { signal }),
  refusal: forwardRefusal,
  confirmed: m.port_forwards_confirmed,
  rolledBack: m.port_forwards_rolled_back,
  rollbackFailed: m.port_forwards_rollback_failed,
  failed: m.port_forwards_failed,
  unknown: m.port_forwards_failed,
});
attachGuardedTxn('port-forwards', txn, m.port_forwards_applying);

// A kept add clears the form; a refusal or rollback keeps the user's input.
let settledID = '';
$effect(() => {
  const t = txn.transaction;
  if (!t || t.id === settledID || t.state !== 'confirmed') return;
  settledID = t.id;
  if (!removing) form = emptyForm();
});

const protos: [ForwardProto, () => string][] = [
  ['tcp', m.port_forwards_proto_tcp],
  ['udp', m.port_forwards_proto_udp],
  ['both', m.port_forwards_proto_both],
];

function label(f: PortForward): string {
  return f.name || f.id;
}

async function add(event: SubmitEvent) {
  event.preventDefault();
  if (txn.busy) return;
  adding = false;
  const ok = await confirm.ask({
    title: m.port_forwards_add_title({ port: form.externalPort.trim() }),
    description: m.port_forwards_add_body({ target: form.targetIP.trim() }),
    action: m.port_forwards_add(),
  });
  if (!ok) return;
  removing = '';
  void txn.run(true);
}

async function remove(f: PortForward) {
  if (txn.busy) return;
  const ok = await confirm.ask({
    title: m.port_forwards_remove_title({ name: label(f) }),
    description: m.port_forwards_remove_body(),
    action: m.port_forwards_remove(),
    tone: 'danger',
  });
  if (!ok) return;
  removing = f.id;
  void txn.run(false);
}
const formId = $props.id();
let adding = $state(false);
</script>

<Section title={m.port_forwards_rules()} description={m.port_forwards_intro()} info={m.guarded_change_info()}>
  {#snippet actions()}
    <Button variant="outline" size="sm" type="button" disabled={txn.busy} onclick={() => { adding = true; }}><Plus aria-hidden="true" />{m.port_forwards_add()}</Button>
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
                  {#if !f.enabled}<span class="ml-2"><Status kind="neutral">{m.port_forwards_disabled()}</Status></span>{/if}
                  <span class="block font-mono text-xs font-normal text-muted-foreground sm:hidden">{f.proto} {f.external_port || '*'} → {targetLabel(f)}</span>
                  {#if !f.owned}<span class="block text-xs font-normal text-muted-foreground sm:hidden">{m.port_forwards_luci()}</span>{/if}
                </Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{f.proto}</Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{f.external_port || '*'}</Table.Cell>
                <Table.Cell class="font-mono text-xs max-sm:hidden">{targetLabel(f)}</Table.Cell>
                <Table.Cell class="text-right">
                  {#if f.owned}
                    <Button variant="ghost" size="icon" type="button" disabled={txn.busy}
                      aria-label={m.port_forwards_remove_name({ name: label(f) })}
                      onclick={() => remove(f)}><Trash2 aria-hidden="true" size={16} /></Button>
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

<Dialog.Root bind:open={adding}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.port_forwards_add()}</Dialog.Title>
      <Dialog.Description>{m.port_forwards_note()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="grid gap-4 sm:grid-cols-2" onsubmit={add}>
      <div class="grid gap-2 sm:col-span-2">
        <Label for="{formId}-name">{m.port_forwards_name()}</Label>
        <Input id="{formId}-name" bind:value={form.name} maxlength={64} autocomplete="off" disabled={txn.busy} placeholder="NAS" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-proto">{m.port_forwards_proto()}</Label>
        <SelectField id="{formId}-proto" bind:value={form.proto} disabled={txn.busy} class="w-full"
          options={protos.map(([value, text]) => ({ value, label: text() }))} />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-ext">{m.port_forwards_external()}</Label>
        <Input id="{formId}-ext" bind:value={form.externalPort} required maxlength={11} autocomplete="off" spellcheck={false} disabled={txn.busy} placeholder="8080" class="font-mono" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-ip">{m.port_forwards_target_ip()}</Label>
        <Input id="{formId}-ip" bind:value={form.targetIP} required maxlength={15} autocomplete="off" spellcheck={false} disabled={txn.busy} placeholder="192.168.1.20" class="font-mono" list="port-forward-clients" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-port">{m.port_forwards_target_port()}</Label>
        <Input id="{formId}-port" bind:value={form.targetPort} maxlength={11} autocomplete="off" spellcheck={false} disabled={txn.busy} placeholder={m.port_forwards_target_port_same()} class="font-mono" />
      </div>
    </form>
    <datalist id="port-forward-clients">
      {#each lan.data?.clients ?? [] as c (c.mac)}
        {#if c.ip}<option value={c.ip}>{clientName(c)}</option>{/if}
      {/each}
    </datalist>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { adding = false; }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={txn.busy}>{txn.applying ? m.port_forwards_applying() : m.port_forwards_add()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<ConfirmDialog {confirm} />
