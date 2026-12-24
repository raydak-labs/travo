<script lang="ts">
import { untrack } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import { FieldError } from '#lib/components/ui/field';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { clientName, type LanClient, type Reservation } from '../api/clients';
import { type ClientEdit, planClientEdit } from '../clients';
import { m } from '../paraglide/messages.js';

let {
  client,
  reservation,
  save,
  close,
}: {
  client: LanClient;
  reservation?: Reservation;
  /** Applies the edit; resolves to an error message, or nothing when it saved. */
  save: (edit: ClientEdit) => Promise<string | undefined>;
  close: () => void;
} = $props();

let open = $state(true);
// The dialog edits a snapshot: a list refresh while it is open must not reset the fields.
const initial = untrack(() => $state.snapshot({ client, reservation }));
let alias = $state(initial.client.alias ?? '');
let reserved = $state(initial.reservation !== undefined);
let ip = $state(initial.reservation?.ip ?? initial.client.ip ?? '');
let hostname = $state(initial.reservation?.name ?? '');
let saving = $state(false);
let failure = $state('');

async function onSubmit(event: SubmitEvent) {
  event.preventDefault();
  if (saving) return;
  const edit = planClientEdit(initial.client, initial.reservation, {
    alias,
    reserved,
    ip,
    name: hostname,
  });
  if (edit.steps.length === 0) {
    open = false;
    return;
  }
  saving = true;
  failure = '';
  const error = await save(edit);
  saving = false;
  if (error) failure = error;
  else open = false;
}
const formId = $props.id();
</script>

<Dialog.Root bind:open>
  <Dialog.Content portalProps={{ disabled: typeof window === "undefined" }}
 onCloseAutoFocus={(event) => { event.preventDefault(); close(); }}>
    <Dialog.Header>
      <Dialog.Title level={2} class="leading-snug break-words">{m.clients_edit_name({ name: clientName(initial.client) })}</Dialog.Title>
      <Dialog.Description class="font-mono">{initial.client.mac}</Dialog.Description>
    </Dialog.Header>
    <form id="{formId}-form" class="grid gap-4" onsubmit={onSubmit}>
    <Label class="grid gap-2">
      {m.clients_alias()}
      <Input bind:value={alias} maxlength={64} autocomplete="off" placeholder={m.clients_alias_hint()} disabled={saving} />
    </Label>
    <Label class="font-normal">
      <Checkbox bind:checked={reserved} disabled={saving} />
      {m.clients_reserve_label()}
    </Label>
    {#if reserved}
      <Label class="grid gap-2">
        {m.clients_reserve_ip()}
        <Input bind:value={ip} required inputmode="decimal" pattern={'\\d{1,3}(\\.\\d{1,3}){3}'} placeholder="192.168.1.50" disabled={saving} />
      </Label>
      <Label class="grid gap-2">
        {m.clients_reserve_host()}
        <Input bind:value={hostname} maxlength={63} pattern={'[A-Za-z0-9]([A-Za-z0-9\\-]*[A-Za-z0-9])?'} autocomplete="off" disabled={saving} />
      </Label>
    {/if}
    {#if failure}
      <FieldError>{failure}</FieldError>
    {/if}
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { open = false; }}>{m.clients_cancel()}</Button>
      <Button variant="default" type="submit" form="{formId}-form" disabled={saving} aria-busy={saving}>{m.clients_save()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
