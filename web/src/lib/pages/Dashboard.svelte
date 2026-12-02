<script lang="ts">
import Wifi from '@lucide/svelte/icons/wifi';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as Collapsible from '#lib/components/ui/collapsible';
import {
  getIpv6SettingsQueryKey,
  getVpnStatusQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { fetchIPv6 } from '../api/ipv6';
import { fetchVpnStatus } from '../api/vpn-status';
import { captiveCardVisible } from '../captive';
import type { dashboardEvents } from '../dashboard-events.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { CONNECT_QUERY, href } from '../router';
import { createTailscaleControl } from '../tailscale-control.svelte';
import { topologyModel } from '../topology';
import CardGrid from '../ui/CardGrid.svelte';
import GroupHeading from '../ui/GroupHeading.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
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
const vpn = apiQuery(() => getVpnStatusQueryKey(), fetchVpnStatus, 10000);
const vpnView = $derived({ ...loadView(vpn), data: vpn.data });
// IPv6 is a setting, not live state: read it once for the map badge.
const ipv6 = apiQuery(() => getIpv6SettingsQueryKey(), fetchIPv6);
const tunnel = createTunnelControl(() => invalidate(getVpnStatusQueryKey()));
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

<div class="flex flex-col gap-6">
  <PageHeader title={m.nav_dashboard()} description={m.dashboard_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" href={`${href('/internet')}?${CONNECT_QUERY}`}><Wifi aria-hidden="true" />{m.wifi_connect()}</Button>
    {/snippet}
  </PageHeader>

  {#if connectivity.data && captiveCardVisible(connectivity.data)}
    <CaptivePortalCard info={connectivity.data} refresh={connectivity.retry} />
  {/if}

  <!-- The map needs width; phones and narrow windows get the same facts from the cards below. -->
  <div class="hidden lg:block">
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

  <!-- From lg the map carries the uplinks (details on hover), so the cards are phone-only. -->
  <div class="lg:hidden">
    <UplinkCards
      sources={topology.sources}
      uplinks={events.uplinks}
      status={{ connectivity: connectivity.status, throughput: throughput.status }}
    />
  </div>

  <div class="flex flex-col gap-3">
    <GroupHeading level={2} label={m.dashboard_group_status()} />
    <CardGrid cols={2}>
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
      <SystemCard {resources} alerts={events.alerts.data?.alerts ?? []} />
    </CardGrid>
  </div>

  <div class="flex flex-col gap-3">
    <GroupHeading level={2} label={m.dashboard_group_traffic()} />
    <div class="flex flex-col gap-6">
      <Section title={m.dashboard_throughput()} description={m.dashboard_traffic_description()}>
        <Collapsible.Root bind:open={trafficOpen}>
          <Collapsible.Trigger>
            {#snippet child({ props })}
              <Button {...props} variant="outline" size="sm" type="button">
                {trafficOpen ? m.dashboard_traffic_hide() : m.dashboard_traffic_show()}
              </Button>
            {/snippet}
          </Collapsible.Trigger>
          <Collapsible.Content class="mt-4">
            <InterfaceTraffic {throughput} />
          </Collapsible.Content>
        </Collapsible.Root>
      </Section>

      <StatsHistoryCard />
    </div>
  </div>
</div>
