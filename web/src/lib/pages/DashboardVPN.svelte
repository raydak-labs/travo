<script lang="ts">
import { getGetVpnProfilesQueryKey, type TailscaleStatus, type TunnelStatus } from '../api/gen';
import { fetchVpnProfiles } from '../api/vpn-status';
import { m } from '../paraglide/messages.js';
import { apiQuery } from '../query';
import { href } from '../router';
import type { TailscaleControl } from '../tailscale-control.svelte';
import type { TopologyModel } from '../topology';
import LinkRow from '../ui/LinkRow.svelte';
import type { LoadStatus } from '../ui/load-status';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import {
  missingProfile,
  type TunnelControl,
  tunnelProfile,
  tunnelStates,
} from '../vpn-tunnel.svelte';
import TailscaleSwitch from './TailscaleSwitch.svelte';
import { tailscaleChip, tailscaleHint } from './tailscale-states';
import VPNTunnelSwitch from './VPNTunnelSwitch.svelte';

// The VPN section of the dashboard: the tunnels with their switches.
let {
  model,
  vpn,
  tunnel,
  leaks,
  tailscale,
  tailscaleControl,
}: {
  model: TopologyModel;
  vpn: { status: LoadStatus; data?: TunnelStatus; retry: () => void };
  tunnel: TunnelControl;
  /** The kill switch is off while the tunnel runs. */
  leaks: boolean;
  tailscale: { status: LoadStatus; data?: TailscaleStatus; retry: () => void };
  tailscaleControl: TailscaleControl;
} = $props();

const tailscaleDescription = $derived(tailscale.data ? tailscaleHint(tailscale.data) : undefined);

// The profile name only refines the row: a failed read leaves it out.
const profiles = apiQuery(() => getGetVpnProfilesQueryKey(), fetchVpnProfiles, 10000);
const wireguard = $derived(vpn.data && tunnelStates[vpn.data.state].label());
const profile = $derived.by(() => {
  if (!vpn.data) return undefined;
  if (vpn.data.state === 'disabled') return missingProfile(profiles.data);
  return tunnelProfile(vpn.data, profiles.data)?.name;
});
</script>

<Section title={m.dashboard_vpn()}>
  <div>
    <LinkRow
      href={href('/vpn')}
      label={m.nav_vpn_wireguard()}
      kind={vpn.data && tunnelStates[vpn.data.state].kind}
      description={wireguard}
      detail={profile}
      load={{ status: vpn.status, retry: vpn.retry, stale: vpn.data !== undefined }}
    >
      {#snippet control()}
        {#if vpn.data}
          {#if leaks}<Status kind="warn">{m.vpn_kill_is_off()}</Status>{/if}
          <VPNTunnelSwitch id="dashboard-vpn-switch" snapshot={vpn.data} control={tunnel}
            canEnable={vpn.data.state === 'configured'} />
        {/if}
      {/snippet}
    </LinkRow>
    {#if model.tailscale !== 'absent'}
      <LinkRow href={href('/vpn/tailscale')} label={m.tailscale_title()} description={tailscaleDescription} kind={tailscale.data && tailscaleChip(tailscale.data).kind}
        load={{ status: tailscale.status, retry: tailscale.retry, stale: tailscale.data !== undefined }}>
        {#snippet control()}
          {#if tailscale.data?.installed}
            <TailscaleSwitch id="dashboard-tailscale-switch" status={tailscale.data}
              control={tailscaleControl} disabled={tailscale.status.state !== 'ready'} />
          {/if}
        {/snippet}
      </LinkRow>
    {/if}
  </div>
</Section>
