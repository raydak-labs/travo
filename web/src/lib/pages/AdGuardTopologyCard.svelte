<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import { topologyRefusal } from '../api/adguard';
import { setAdGuardTopology } from '../api/gen';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

// ADR 0021: AdGuard Home on port 53 in front of dnsmasq. Lazy chunk of the Services page.
let {
  expert,
  hosts = [],
  busy = false,
  refresh,
}: { expert: boolean; hosts?: string[]; busy?: boolean; refresh: () => unknown } = $props();

const txn = createGuardedTxn<boolean>(() => refresh(), {
  submit: (on, signal) => setAdGuardTopology({ mode: on ? 'expert' : 'default' }, { signal }),
  refusal: topologyRefusal,
  confirmed: m.adguard_topology_confirmed,
  rolledBack: m.adguard_topology_rolled_back,
  rollbackFailed: m.adguard_topology_rollback_failed,
  failed: m.adguard_err_failed,
});
attachGuardedTxn('adguard-topology', txn, m.adguard_topology_applying);
const confirm = createConfirm();

async function toggle(on: boolean) {
  if (txn.busy) return;
  const ok = await confirm.ask({
    title: on ? m.adguard_topology_confirm_on_title() : m.adguard_topology_confirm_off_title(),
    description: on ? m.adguard_topology_confirm_on() : m.adguard_topology_confirm_off(),
    action: on ? m.adguard_topology_turn_on() : m.adguard_topology_turn_off(),
    tone: on ? 'danger' : 'default',
  });
  if (ok) void txn.run(on);
}
</script>

<Section title={m.adguard_topology_title()} info={m.adguard_topology_intro()}>
  <SettingsRow label={expert ? m.adguard_topology_state_expert() : m.adguard_topology_state_default()}
    description={!expert ? m.adguard_topology_short() : hosts.length > 0 ? m.adguard_topology_hosts({ hosts: hosts.join(', ') }) : undefined}>
    {#snippet control()}
      {#if expert}<Status kind="warn">{m.adguard_topology_expert()}</Status>{/if}
      <Button variant="outline" size="sm" type="button" disabled={txn.busy || busy} onclick={() => toggle(!expert)}>
        {txn.applying ? m.adguard_topology_applying() : expert ? m.adguard_topology_turn_off() : m.adguard_topology_turn_on()}
      </Button>
    {/snippet}
  </SettingsRow>
</Section>

<ConfirmDialog {confirm} />
