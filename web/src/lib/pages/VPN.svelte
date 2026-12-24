<script lang="ts">
import { onDestroy } from 'svelte';
import { href } from '../router';
import '../api/client';
import {
  getGetTailscaleQueryKey,
  getGetVpnProfilesQueryKey,
  getGetVpnStatusQueryKey,
} from '../api/gen';
import { fetchTailscale } from '../api/tailscale';
import { fetchVpnProfiles, fetchVpnStatus } from '../api/vpn-status';
import { formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { createTailscaleControl } from '../tailscale-control.svelte';
import Columns from '../ui/Columns.svelte';
import LinkRow from '../ui/LinkRow.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import { createTunnelControl, tunnelStates } from '../vpn-tunnel.svelte';
import TailscaleSwitch from './TailscaleSwitch.svelte';
import { tailscaleChip, tailscaleHint } from './tailscale-states';
import VPNDNSRow from './VPNDNSRow.svelte';
import VPNKillSwitchRow from './VPNKillSwitchRow.svelte';
import VPNSplitRow from './VPNSplitRow.svelte';
import VPNTunnelSwitch from './VPNTunnelSwitch.svelte';

// The VPN overview: every VPN with its state and switch, then the rules for tunnel traffic.
const status = apiQuery(() => getGetVpnStatusQueryKey(), fetchVpnStatus, 10000);
const profiles = apiQuery(() => getGetVpnProfilesQueryKey(), fetchVpnProfiles);
const tailscale = apiQuery(() => getGetTailscaleQueryKey(), fetchTailscale, 10000);
const tunnel = createTunnelControl(() => invalidate(getGetVpnStatusQueryKey()));
const tailscaleControl = createTailscaleControl(() => invalidate(getGetTailscaleQueryKey()));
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
  // Selecting a profile does not restart the tunnel, so one that is up may still use another.
  return snapshot.state === 'configured' ? `${state} · ${profile.name}` : `${state}${age}`;
});

const tailscaleDescription = $derived.by(() => {
  const st = tailscale.data;
  if (!st) return undefined;
  if (!st.installed) return `${m.tailscale_state_absent()} · ${m.tailscale_install_hint()}`;
  return tailscaleHint(st);
});
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_vpn()} description={m.vpn_page_description()} />

  <Columns>
    {#snippet first()}
      <Section title={m.vpn_connections()}>
        <div>
          <LinkRow href={href('/vpn/wireguard')} label={m.nav_vpn_wireguard()} description={wireguardHint} kind={status.data && tunnelStates[status.data.state].kind}>
            {#snippet control()}
              <LoadState {...loadView(status)}>
                {#if status.data}
                  <VPNTunnelSwitch id="vpn-tunnel-switch" snapshot={status.data} control={tunnel} canEnable={Boolean(profiles.data?.selected_id)} />
                {/if}
              </LoadState>
            {/snippet}
          </LinkRow>
          <LinkRow href={href('/vpn/tailscale')} label={m.nav_vpn_tailscale()} description={tailscaleDescription} kind={tailscale.data && tailscaleChip(tailscale.data).kind}>
            {#snippet control()}
              <LoadState {...loadView(tailscale)}>
                {#if tailscale.data}
                  {@const st = tailscale.data}
                  {#if st.installed}
                    <TailscaleSwitch id="vpn-tailscale-switch" status={st} control={tailscaleControl} disabled={!tailscale.isSuccess} />
                  {/if}
                {/if}
              </LoadState>
            {/snippet}
          </LinkRow>
        </div>
      </Section>
    {/snippet}
    {#snippet second()}
      <Section title={m.vpn_traffic_rules()}>
        <div>
          <VPNKillSwitchRow tunnel={status.data} stale={status.isError} />
          <VPNSplitRow />
          <VPNDNSRow connected={status.data?.state === 'connected'} />
        </div>
      </Section>
    {/snippet}
  </Columns>
</div>
