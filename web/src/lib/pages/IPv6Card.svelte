<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import { setIpv6Settings } from '../api/gen';
import { getIpv6SettingsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { fetchIPv6, ipv6Refusal } from '../api/ipv6';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getIpv6SettingsQueryKey(), fetchIPv6);
const txn = createGuardedTxn<boolean>(() => invalidate(getIpv6SettingsQueryKey()), {
  submit: (enabled, signal) => setIpv6Settings({ body: { enabled }, signal }),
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

<Section title={m.ipv6_title()} description={m.ipv6_intro()}>
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      {@const on = loader.data.enabled}
      <SettingsRow label={m.vpn_status_label()}>
        {#snippet control()}
          <Status kind={on ? 'ok' : 'neutral'}>{on ? m.ipv6_state_on() : m.ipv6_state_off()}</Status>
          <Button variant="outline" size="sm" type="button" disabled={txn.busy} onclick={() => toggle(!on)}>
            {txn.applying ? m.ipv6_applying() : on ? m.ipv6_turn_off() : m.ipv6_turn_on()}
          </Button>
        {/snippet}
      </SettingsRow>
    {/if}
  </LoadState>
</Section>

<ConfirmDialog {confirm} />
