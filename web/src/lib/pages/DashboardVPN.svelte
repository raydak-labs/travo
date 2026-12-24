<script lang="ts">
import {
  getGetVpnKillSwitchQueryKey,
  getGetVpnProfilesQueryKey,
  type TailscaleStatus,
  type TunnelStatus,
} from '../api/gen';
import { fetchKillSwitch, fetchVpnProfiles } from '../api/vpn-status';
import { m } from '../paraglide/messages.js';
import { apiQuery } from '../query';
import { href } from '../router';
import type { TailscaleControl } from '../tailscale-control.svelte';
import type { TopologyModel } from '../topology';
import LinkRow from '../ui/LinkRow.svelte';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import { type TunnelControl, tunnelProfile, tunnelStates } from '../vpn-tunnel.svelte';
import TailscaleSwitch from './TailscaleSwitch.svelte';
import { tailscaleChip, tailscaleHint } from './tailscale-states';
import VPNTunnelSwitch from './VPNTunnelSwitch.svelte';

// The VPN section of the dashboard: the tunnels with their switches.
let {
  model,
  vpn,
  tunnel,
  tailscale,
  tailscaleControl,
}: {
  model: TopologyModel;
  vpn: { status: LoadStatus; data?: TunnelStatus; retry: () => void };
  tunnel: TunnelControl;
  tailscale: { status: LoadStatus; data?: TailscaleStatus; retry: () => void };
  tailscaleControl: TailscaleControl;
} = $props();

const tailscaleDescription = $derived(tailscale.data ? tailscaleHint(tailscale.data) : undefined);

// The profile name and the kill switch only refine the row: a failed read leaves them out.
const profiles = apiQuery(() => getGetVpnProfilesQueryKey(), fetchVpnProfiles, 10000);
const killSwitch = apiQuery(() => getGetVpnKillSwitchQueryKey(), fetchKillSwitch, 30_000);
const wireguard = $derived(vpn.data && tunnelStates[vpn.data.state].label());
const profile = $derived.by(() => {
  if (!vpn.data) return undefined;
  if (vpn.data.state === 'disabled') return m.vpn_no_profile();
  return tunnelProfile(vpn.data, profiles.data)?.name;
});
// The two states that surprise people: off while the tunnel runs (traffic can leak) and on
// while it does not (LAN devices have no internet).
const killHint = $derived.by(() => {
  if (!vpn.data || vpn.data.stale || vpn.status.state !== 'ready') return undefined;
  if (killSwitch.isError || !killSwitch.data) return undefined;
  const connected = vpn.data.state === 'connected';
  if (connected === killSwitch.data.enabled) return undefined;
  return connected ? 'leaks' : 'blocks';
});
</script>

{#snippet lanBlocked()}<Status kind="warn">{m.vpn_kill_blocks_lan()}</Status>{/snippet}

<Section title={m.dashboard_vpn()}>
  <div>
    <LinkRow
      href={href('/vpn')}
      label={m.nav_vpn_wireguard()}
      kind={vpn.data && tunnelStates[vpn.data.state].kind}
      description={wireguard}
      detail={profile}
      below={killHint === 'blocks' ? lanBlocked : undefined}
    >
      {#snippet control()}
        <LoadState status={vpn.status} retry={vpn.retry} stale={vpn.data !== undefined}>
          {#if vpn.data}
            {#if killHint === 'leaks'}<Status kind="warn">{m.vpn_kill_is_off()}</Status>{/if}
            <VPNTunnelSwitch id="dashboard-vpn-switch" snapshot={vpn.data} control={tunnel}
              canEnable={vpn.data.state === 'configured'} />
          {/if}
        </LoadState>
      {/snippet}
    </LinkRow>
    {#if model.tailscale !== 'absent'}
      <LinkRow href={href('/vpn/tailscale')} label={m.tailscale_title()} description={tailscaleDescription} kind={tailscale.data && tailscaleChip(tailscale.data).kind}>
        {#snippet control()}
          <LoadState status={tailscale.status} retry={tailscale.retry} stale={tailscale.data !== undefined}>
            {#if tailscale.data?.installed}
              <TailscaleSwitch id="dashboard-tailscale-switch" status={tailscale.data}
                control={tailscaleControl} disabled={tailscale.status.state !== 'ready'} />
            {/if}
          </LoadState>
        {/snippet}
      </LinkRow>
    {/if}
  </div>
</Section>
