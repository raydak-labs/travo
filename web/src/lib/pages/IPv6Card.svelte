<script lang="ts">
import Switch from '#lib/components/ui/switch/switch.svelte';
import { getGetIpv6SettingsQueryKey, setIpv6Settings } from '../api/gen';
import { fetchIPv6, ipv6Refusal } from '../api/ipv6';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';

const loader = apiQuery(() => getGetIpv6SettingsQueryKey(), fetchIPv6);
const txn = createGuardedTxn<boolean>(() => invalidate(getGetIpv6SettingsQueryKey()), {
  submit: (enabled, signal) => setIpv6Settings({ enabled }, { signal }),
  refusal: ipv6Refusal,
  confirmed: m.ipv6_confirmed,
  rolledBack: m.ipv6_rolled_back,
  rollbackFailed: m.ipv6_rollback_failed,
  failed: m.ipv6_failed,
});
attachGuardedTxn('ipv6', txn, m.ipv6_applying);
const confirm = createConfirm();

async function toggle(enabled: boolean) {
  if (txn.busy) return;
  const ok = await confirm.ask({
    title: enabled ? m.ipv6_confirm_on_title() : m.ipv6_confirm_off_title(),
    description: m.ipv6_confirm(),
    action: enabled ? m.ipv6_turn_on() : m.ipv6_turn_off(),
  });
  if (ok) void txn.run(enabled);
}
</script>

<Section title={m.ipv6_title()} description={m.ipv6_intro()} info={m.guarded_change_info()}>
  {#snippet actions()}
    {#if loader.data}
      {@const on = loader.data.enabled}
      <Switch aria-label={m.ipv6_title()} disabled={txn.busy} bind:checked={() => on, (next) => void toggle(next)} />
    {/if}
  {/snippet}
  <!-- The switch above is the content; a first load or a failed reread still needs its message. -->
  {#if !loader.data || loader.isError}
    <LoadState {...loadView(loader)}><span></span></LoadState>
  {/if}
</Section>

<ConfirmDialog {confirm} />
