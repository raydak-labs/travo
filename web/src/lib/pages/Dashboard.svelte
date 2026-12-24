<script lang="ts">
import Wifi from '@lucide/svelte/icons/wifi';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as Collapsible from '#lib/components/ui/collapsible';
import { getGetIpv6SettingsQueryKey, getGetVpnStatusQueryKey } from '../api/gen';
import { fetchIPv6 } from '../api/ipv6';
import { fetchVpnStatus } from '../api/vpn-status';
import { captiveCardVisible } from '../captive';
import type { dashboardEvents } from '../dashboard-events.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { CONNECT_QUERY, href } from '../router';
import { createTailscaleControl } from '../tailscale-control.svelte';
import { topologyModel } from '../topology';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import { createTunnelControl } from '../vpn-tunnel.svelte';
import CaptivePortalCard from './CaptivePortalCard.svelte';
import InterfaceTraffic from './InterfaceTraffic.svelte';
import QuickStatus from './QuickStatus.svelte';
import StatsHistoryCard from './StatsHistoryCard.svelte';
import SystemCard from './SystemCard.svelte';
import TopologyDiagram from './TopologyDiagram.svelte';
import UplinkCards from './UplinkCards.svelte';

let {
  events,
}: {
  events: Pick<
    typeof dashboardEvents,
    'connectivity' | 'resources' | 'throughput' | 'tailscale' | 'uplinks' | 'clients' | 'alerts'
  >;
} = $props();

const connectivity = $derived(events.connectivity);
const resources = $derived(events.resources);
const throughput = $derived(events.throughput);
const tailscale = $derived(events.tailscale);
// Same status poll and guarded toggle as the VPN page: Enable, then Confirm (two taps).
const vpn = apiQuery(() => getGetVpnStatusQueryKey(), fetchVpnStatus, 10000);
const vpnView = $derived({ ...loadView(vpn), data: vpn.data });
// IPv6 is a setting, not live state: read it once for the map badge.
const ipv6 = apiQuery(() => getGetIpv6SettingsQueryKey(), fetchIPv6);
const tunnel = createTunnelControl(() => invalidate(getGetVpnStatusQueryKey()));
const tailscaleControl = createTailscaleControl(() => events.tailscale.retry());
const topology = $derived(
  topologyModel({
    uplinks: events.uplinks.data,
    connectivity: connectivity.data,
    throughput: throughput.data,
    clients: events.clients.data,
    resources: resources.data,
    tailscale: tailscale.data,
    vpn: vpn.data,
  }),
);
onDestroy(() => {
  tunnel.stop();
  tailscaleControl.stop();
});

let trafficOpen = $state(false);
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_dashboard()} description={m.dashboard_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" href={`${href('/internet')}?${CONNECT_QUERY}`}><Wifi aria-hidden="true" />{m.wifi_connect()}</Button>
    {/snippet}
  </PageHeader>

  {#if connectivity.data && captiveCardVisible(connectivity.data)}
    <CaptivePortalCard info={connectivity.data} refresh={connectivity.retry} />
  {/if}

  <div class="grid gap-8 @min-[60rem]/page:grid-cols-[minmax(0,1fr)_22rem] @5xl/page:grid-cols-[minmax(0,1fr)_24rem] @7xl/page:grid-cols-[minmax(0,1fr)_26rem]">
  <!-- The map needs width; phones and narrow windows get the same facts from the cards below. -->
  <!-- The map fills the height of the column beside it. -->
  <div class="hidden lg:block [&>section]:h-full [&_[data-slot=card]]:flex-1 [&_[data-slot=card]]:justify-center">
    <Section title={m.topology_title()}>
      <TopologyDiagram
        model={topology}
        uplinks={events.uplinks.data}
        ipv6={ipv6.data?.enabled}
        resources={resources.data}
        status={{
          uplinks: events.uplinks.status,
          connectivity: connectivity.status,
          throughput: throughput.status,
          clients: events.clients.status,
          vpn: vpnView.status,
        }}
      />
    </Section>
  </div>
  <div class="flex min-w-0 flex-col gap-8">
    <QuickStatus
      model={topology}
      status={{
        connectivity: connectivity.status,
        clients: events.clients.status,
        throughput: throughput.status,
      }}
      vpn={vpnView}
      {tunnel}
      {tailscale}
      {tailscaleControl}
    />
  <!-- From lg the map carries the uplinks (details on hover), so this card is phone-only. -->
    <div class="lg:hidden">
      <UplinkCards
        sources={topology.sources}
        internet={topology.uplinkInternet}
        uplinks={events.uplinks}
        status={{ connectivity: connectivity.status, throughput: throughput.status }}
      />
    </div>
    <SystemCard {resources} alerts={events.alerts.data?.alerts ?? []} />
  </div>
  </div>

  <StatsHistoryCard />

  <Collapsible.Root bind:open={trafficOpen}>
    <Section title={m.dashboard_throughput()}>
      <div>
      <SettingsRow label={m.dashboard_traffic_row()} description={m.dashboard_traffic_description()}>
      {#snippet control()}
        <Collapsible.Trigger>
          {#snippet child({ props })}
            <Button {...props} variant="outline" size="sm" type="button">
              {trafficOpen ? m.dashboard_traffic_hide() : m.dashboard_traffic_show()}
            </Button>
          {/snippet}
        </Collapsible.Trigger>
      {/snippet}
      </SettingsRow>
      </div>
      <Collapsible.Content class="data-[state=closed]:hidden"><InterfaceTraffic {throughput} /></Collapsible.Content>
    </Section>
  </Collapsible.Root>
</div>
