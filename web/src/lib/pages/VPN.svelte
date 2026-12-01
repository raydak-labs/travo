<script lang="ts">
import { onDestroy } from 'svelte';
import { href } from '../router';
import '../api/client';
import { getVpnProfiles } from '../api/gen';
import {
  getTailscaleQueryKey,
  getVpnProfilesQueryKey,
  getVpnStatusQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { fetchTailscale, tailscalePhase } from '../api/tailscale';
import { fetchVpnStatus } from '../api/vpn-status';
import { formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { createTailscaleControl } from '../tailscale-control.svelte';
import CardGrid from '../ui/CardGrid.svelte';
import LinkRow from '../ui/LinkRow.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import { createTunnelControl, tunnelStates } from '../vpn-tunnel.svelte';
import TailscaleSwitch from './TailscaleSwitch.svelte';
import { tailscaleStates } from './tailscale-states';
import VPNDNSRow from './VPNDNSRow.svelte';
import VPNKillSwitchRow from './VPNKillSwitchRow.svelte';
import VPNSplitRow from './VPNSplitRow.svelte';
import VPNTunnelSwitch from './VPNTunnelSwitch.svelte';

// The VPN overview: every VPN with its state and switch, then the rules for tunnel traffic.
const status = apiQuery(() => getVpnStatusQueryKey(), fetchVpnStatus, 10000);
const profiles = apiQuery(
  () => getVpnProfilesQueryKey(),
  async (signal) => {
    const result = await getVpnProfiles({ signal });
    if (!result.data) throw new Error(m.vpn_unavailable());
    return result.data;
  },
);
const tailscale = apiQuery(() => getTailscaleQueryKey(), fetchTailscale, 10000);
const tunnel = createTunnelControl(() => invalidate(getVpnStatusQueryKey()));
const tailscaleControl = createTailscaleControl(() => invalidate(getTailscaleQueryKey()));
onDestroy(() => {
  tunnel.stop();
  tailscaleControl.stop();
});

const wireguardHint = $derived.by(() => {
  const snapshot = status.data;
  if (!snapshot) return undefined;
  const state = tunnelStates[snapshot.state].label();
  const profile = profiles.data?.profiles.find((p) => p.id === profiles.data?.selected_id);
  if (!profile) return `${state} · ${m.vpn_no_profile()}`;
  const age =
    snapshot.handshake_age_seconds !== null
      ? ` · ${m.vpn_handshake_age({ age: formatUptime(snapshot.handshake_age_seconds) })}`
      : '';
  return `${state} · ${profile.name}${age}`;
});

const tailscaleHint = $derived.by(() => {
  const st = tailscale.data;
  if (!st) return undefined;
  if (!st.installed) return `${m.tailscale_state_absent()} · ${m.tailscale_install_hint()}`;
  return tailscaleStates[tailscalePhase(st)].label();
});
</script>

<div class="flex flex-col gap-6">
  <PageHeader title={m.nav_vpn()} description={m.vpn_page_description()} />

  <CardGrid cols={2}>
  <Section title={m.vpn_connections()}>
    <div>
      <LinkRow href={href('/vpn/wireguard')} label={m.nav_vpn_wireguard()} description={wireguardHint}>
        {#snippet control()}
          <LoadState {...loadView(status)}>
            {#if status.data}
              <VPNTunnelSwitch id="vpn-tunnel-switch" snapshot={status.data} control={tunnel} canEnable={Boolean(profiles.data?.selected_id)} />
            {/if}
          </LoadState>
        {/snippet}
      </LinkRow>
      <LinkRow href={href('/vpn/tailscale')} label={m.nav_vpn_tailscale()} description={tailscaleHint}>
        {#snippet control()}
          <LoadState {...loadView(tailscale)}>
            {#if tailscale.data}
              {@const st = tailscale.data}
              {#if st.installed}
                <TailscaleSwitch id="vpn-tailscale-switch" status={st} control={tailscaleControl} disabled={!tailscale.isSuccess} />
              {:else}
                <Status kind="neutral">{m.tailscale_state_absent()}</Status>
              {/if}
            {/if}
          </LoadState>
        {/snippet}
      </LinkRow>
    </div>
  </Section>

  <Section title={m.vpn_traffic_rules()}>
    <div>
      <VPNKillSwitchRow tunnel={status.data} />
      <VPNSplitRow />
      <VPNDNSRow />
    </div>
  </Section>
  </CardGrid>
</div>
