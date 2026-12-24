<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { clientName, fetchClients } from '../api/clients';
import { getListClientsQueryKey } from '../api/gen';
import type { ForwardForm, ForwardProto } from '../api/port-forwards';
import { m } from '../paraglide/messages.js';
import { apiQuery } from '../query';
import SelectField from '../ui/SelectField.svelte';

let {
  open = $bindable(),
  form = $bindable(),
  editing,
  busy,
  save,
}: {
  open: boolean;
  form: ForwardForm;
  /** Changes an existing forward instead of adding one. */
  editing: boolean;
  busy: boolean;
  save: () => void;
} = $props();

// LAN clients only feed the target suggestions; the form works without them.
const lan = apiQuery(() => getListClientsQueryKey(), fetchClients);
const formId = $props.id();

const protos: [ForwardProto, () => string][] = [
  ['tcp', m.port_forwards_proto_tcp],
  ['udp', m.port_forwards_proto_udp],
  ['both', m.port_forwards_proto_both],
];

function submit(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  open = false;
  save();
}
</script>

<Dialog.Root bind:open>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{editing ? m.port_forwards_edit() : m.port_forwards_add()}</Dialog.Title>
      <Dialog.Description>{m.port_forwards_note()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="grid gap-4 sm:grid-cols-2" onsubmit={submit}>
      <div class="grid gap-2 sm:col-span-2">
        <Label for="{formId}-name">{m.port_forwards_name()}</Label>
        <Input id="{formId}-name" bind:value={form.name} maxlength={64} autocomplete="off" disabled={busy} placeholder="NAS" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-proto">{m.port_forwards_proto()}</Label>
        <SelectField id="{formId}-proto" bind:value={form.proto} disabled={busy} class="w-full"
          options={protos.map(([value, text]) => ({ value, label: text() }))} />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-ext">{m.port_forwards_external()}</Label>
        <Input id="{formId}-ext" bind:value={form.externalPort} required maxlength={11} autocomplete="off" spellcheck={false} disabled={busy} placeholder="8080" class="font-mono" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-ip">{m.port_forwards_target_ip()}</Label>
        <Input id="{formId}-ip" bind:value={form.targetIP} required maxlength={15} autocomplete="off" spellcheck={false} disabled={busy} placeholder="192.168.1.20" class="font-mono" list="port-forward-clients" />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-port">{m.port_forwards_target_port()}</Label>
        <Input id="{formId}-port" bind:value={form.targetPort} maxlength={11} autocomplete="off" spellcheck={false} disabled={busy} placeholder={m.port_forwards_target_port_same()} class="font-mono" />
      </div>
    </form>
    <datalist id="port-forward-clients">
      {#each lan.data?.clients ?? [] as c (c.mac)}
        {#if c.ip}<option value={c.ip}>{clientName(c)}</option>{/if}
      {/each}
    </datalist>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { open = false; }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={busy}>{editing ? m.port_forwards_save() : m.port_forwards_add()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
