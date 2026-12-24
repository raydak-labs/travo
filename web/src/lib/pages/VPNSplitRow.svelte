<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Label from '#lib/components/ui/label/label.svelte';
import Textarea from '#lib/components/ui/textarea/textarea.svelte';
import '../api/client';
import { getGetVpnSplitQueryKey, setVpnSplit } from '../api/gen';
import { fetchSplit } from '../api/vpn-status';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import { parseRoutes, splitRefusal } from '../vpn-tunnel.svelte';

const split = apiQuery(() => getGetVpnSplitQueryKey(), fetchSplit, 10000);
const formId = $props.id();
let open = $state(false);
let draft = $state<string>();
const text = $derived(draft ?? split.data?.routes.join('\n') ?? '');
const txn = createGuardedTxn(
  (settled) => {
    if (settled) draft = undefined;
    return invalidate(getGetVpnSplitQueryKey());
  },
  {
    submit: (_input, signal) => setVpnSplit({ routes: parseRoutes(text) }, { signal }),
    refusal: splitRefusal,
    confirmed: m.vpn_split_confirmed,
    rolledBack: m.vpn_split_rolled_back,
    rollbackFailed: m.vpn_tunnel_rollback_failed,
    failed: m.vpn_split_failed,
  },
);
attachGuardedTxn('vpn-split', txn, m.vpn_tunnel_applying);

async function save(event: SubmitEvent) {
  event.preventDefault();
  open = false;
  await txn.run();
  // A refusal comes back to the edits.
  if (txn.error && !txn.transaction) open = true;
}
</script>

<!-- One row in the VPN page's traffic rules; the routes are edited in a dialog. -->
<SettingsRow label={m.vpn_split()} description={split.data ? (split.data.routes.length ? m.vpn_split_on({ count: split.data.routes.length }) : m.vpn_split_full()) : m.vpn_split_short()} info={m.vpn_split_help()}>
  {#snippet below()}
    {#if !split.isSuccess}
      <LoadState {...loadView(split)}><span></span></LoadState>
    {/if}
  {/snippet}
  {#snippet control()}
    {#if split.data}
      <Button variant="outline" size="sm" type="button" disabled={txn.busy} onclick={() => { draft = undefined; open = true; }}>{m.vpn_split_edit()}</Button>
    {/if}
  {/snippet}
</SettingsRow>

<Dialog.Root bind:open>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.vpn_split()}</Dialog.Title>
      <Dialog.Description>{m.vpn_split_help()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="grid gap-2" onsubmit={save}>
      <Label for="{formId}-routes">{m.vpn_split_routes()}</Label>
      <Textarea id="{formId}-routes" class="w-full font-mono" rows={6} value={text} oninput={(event) => { draft = event.currentTarget.value; }} spellcheck="false" placeholder="10.0.0.0/8"></Textarea>
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { open = false; }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId}>{m.vpn_split_save()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
