<script lang="ts">
import Switch from '#lib/components/ui/switch/switch.svelte';
import '../api/client';
import { getGetVpnKillSwitchQueryKey, setVpnKillSwitch, type TunnelStatus } from '../api/gen';
import { fetchKillSwitch } from '../api/vpn-status';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { killSwitchRefusal } from '../vpn-tunnel.svelte';

let {
  tunnel,
  stale = false,
}: { tunnel?: TunnelStatus /** The tunnel's last read failed. */; stale?: boolean } = $props();

const state = apiQuery(() => getGetVpnKillSwitchQueryKey(), fetchKillSwitch, 10000);
const txn = createGuardedTxn<boolean>(() => invalidate(getGetVpnKillSwitchQueryKey()), {
  submit: (enabled, signal) => setVpnKillSwitch({ enabled }, { signal }),
  refusal: killSwitchRefusal,
  confirmed: m.vpn_kill_confirmed,
  rolledBack: m.vpn_kill_rolled_back,
  rollbackFailed: m.vpn_kill_rollback_failed,
  failed: m.vpn_kill_failed,
});
attachGuardedTxn('vpn-killswitch', txn, m.vpn_kill_applying);
const connected = $derived(tunnel?.state === 'connected' && !tunnel.stale);
const confirm = createConfirm();

// Both directions change who reaches the internet: on cuts LAN off while the tunnel is
// down, off lets LAN fall back to the uplink.
async function change(enable: boolean) {
  const ok = await confirm.ask({
    title: enable ? m.vpn_kill_enable_title() : m.vpn_kill_disable_title(),
    description: enable ? m.vpn_kill_on_help() : m.vpn_kill_off_help(),
    action: enable ? m.vpn_kill_enable() : m.vpn_kill_disable(),
    tone: enable ? 'default' : 'danger',
  });
  if (ok) void txn.run(enable);
}
</script>

<!-- One row in the VPN page's traffic rules; the switch confirms both directions. -->
<SettingsRow
  label={m.vpn_kill()}
  for="vpn-kill-switch"
  description={state.data && !state.data.enabled && !connected
    ? m.vpn_kill_needs_tunnel()
    : state.data?.enabled
      ? m.vpn_kill_on_help()
      : m.vpn_kill_off_help()}
>
  {#snippet control()}
    <LoadState {...loadView(state)}>
      {#if state.data}
        {@const on = state.data.enabled}
        <!-- The one leak risk on the page: LAN traffic is unprotected the moment the tunnel drops. -->
        {#if connected && !on}
          <span class={stale ? 'opacity-60' : ''}><Status kind="warn">{m.vpn_kill_leak_risk()}</Status></span>
          {#if stale}<Status kind="stale">{m.load_stale()}</Status>{/if}
        {/if}
        <Switch
          id="vpn-kill-switch"
          bind:checked={() => on, (value) => void change(value)}
          disabled={txn.busy || (!on && !connected)}
        />
      {/if}
    </LoadState>
  {/snippet}
</SettingsRow>

<ConfirmDialog {confirm} />
