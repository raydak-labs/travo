<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import { getGetWanSettingsQueryKey, setWanSettings } from '../api/gen';
import {
  fetchWAN,
  requestFrom,
  type WanForm,
  type WanProto,
  formFrom as wanFormFrom,
  wanRefusal,
} from '../api/wan';
import { formFrom } from '../form.svelte';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import SecretInput from '../ui/SecretInput.svelte';
import SelectField from '../ui/SelectField.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

// The WAN settings. Mounted with the page, not with the dialog: the transaction and refused edits
// outlive a closed dialog.
let { open = $bindable(false) }: { open?: boolean } = $props();

const wan = apiQuery(() => getGetWanSettingsQueryKey(), fetchWAN);
let form = $state<WanForm>({
  proto: 'dhcp',
  ipaddr: '',
  gateway: '',
  dns: '',
  username: '',
  password: '',
});
const formSync = formFrom(wan, (data) => {
  form = wanFormFrom(data);
});
const txn = createGuardedTxn(() => invalidate(getGetWanSettingsQueryKey()), {
  submit: (_input, signal) => setWanSettings(requestFrom(form), { signal }),
  refusal: wanRefusal,
  confirmed: m.wan_confirmed,
  rolledBack: m.wan_rolled_back,
  rollbackFailed: m.wan_rollback_failed,
  failed: m.wan_failed,
});
attachGuardedTxn('wan', txn, m.wan_applying);
// Save only offers itself once a field differs from what the router reported.
const dirty = $derived(
  wan.data !== undefined && JSON.stringify(form) !== JSON.stringify(wanFormFrom(wan.data)),
);
const confirm = createConfirm();

// A settled transaction (kept or rolled back) refills the form from the next load; a refusal
// keeps the user's edits.
let settledID = '';
$effect(() => {
  const t = txn.transaction;
  if (!t || t.state === 'pending' || t.state === 'restoring' || t.id === settledID) return;
  settledID = t.id;
  formSync.refill();
});

const protos: [WanProto, () => string][] = [
  ['dhcp', m.wan_proto_dhcp],
  ['static', m.wan_proto_static],
  ['pppoe', m.wan_proto_pppoe],
];

async function save(event: SubmitEvent) {
  event.preventDefault();
  if (txn.busy) return;
  const ok = await confirm.ask({
    title: m.wan_confirm_title(),
    description: m.wan_confirm(),
    action: m.wan_apply(),
  });
  if (!ok) return;
  // Its Keep or Roll back is on the page; a refusal comes back to the edits.
  open = false;
  await txn.run();
  if (txn.error && !txn.transaction) open = true;
}

function cancel() {
  open = false;
  if (wan.data && !txn.busy) form = wanFormFrom(wan.data);
}
const formId = $props.id();
</script>

{#snippet field(id: string, label: string, input: import('svelte').Snippet<[string]>)}
  <SettingsRow {label} for={id}>
    {#snippet control()}{@render input(id)}{/snippet}
  </SettingsRow>
{/snippet}

<Dialog.Root bind:open={() => open, (next) => { if (next) open = true; else cancel(); }}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.wan_title()}</Dialog.Title>
      <Dialog.Description>{m.wan_intro()} {m.guarded_change_info()}</Dialog.Description>
    </Dialog.Header>
  <LoadState {...loadView(wan)}>
    {#if wan.data}
      <form id={formId} onsubmit={save}>
        <SettingsRow label={m.wan_proto()} for="{formId}-proto" description={m.wan_device({ device: wan.data.device })}>
          {#snippet control()}
            <SelectField id="{formId}-proto" bind:value={form.proto} class="w-64" disabled={txn.busy}
              options={protos.map(([value, label]) => ({ value, label: label() }))} />
          {/snippet}
        </SettingsRow>
        {#if form.proto === 'static'}
          {#snippet ip(id: string)}<Input {id} class="w-64" bind:value={form.ipaddr} required maxlength={18} placeholder="203.0.113.5/24" autocomplete="off" spellcheck={false} disabled={txn.busy} />{/snippet}
          {#snippet gw(id: string)}<Input {id} class="w-64" bind:value={form.gateway} required maxlength={15} placeholder="203.0.113.1" autocomplete="off" spellcheck={false} disabled={txn.busy} />{/snippet}
          {#snippet dns(id: string)}<Input {id} class="w-64" bind:value={form.dns} maxlength={80} placeholder="1.1.1.1, 9.9.9.9" autocomplete="off" spellcheck={false} disabled={txn.busy} />{/snippet}
          {@render field(`${formId}-ip`, m.wan_ipaddr(), ip)}
          {@render field(`${formId}-gw`, m.wan_gateway(), gw)}
          {@render field(`${formId}-dns`, m.wan_dns(), dns)}
        {:else if form.proto === 'pppoe'}
          {#snippet user(id: string)}<Input {id} class="w-64" bind:value={form.username} required maxlength={128} autocomplete="off" spellcheck={false} disabled={txn.busy} />{/snippet}
          {#snippet pass(id: string)}<SecretInput {id} class="w-64" bind:value={form.password} maxlength={128} autocomplete="new-password" required={!wan.data?.password_set} disabled={txn.busy} placeholder={wan.data?.password_set ? m.wan_password_keep() : ''} />{/snippet}
          {@render field(`${formId}-user`, m.wan_username(), user)}
          {@render field(`${formId}-pass`, m.wan_password(), pass)}
        {/if}
      </form>
    {/if}
  </LoadState>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={cancel}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={txn.busy || !dirty}>{m.wan_apply()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<ConfirmDialog {confirm} />
