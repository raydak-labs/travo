<script lang="ts">
import Wifi from '@lucide/svelte/icons/wifi';
import Button from '#lib/components/ui/button/button.svelte';
import { goto } from '$app/navigation';
import { page } from '$app/state';
import { m } from '../paraglide/messages.js';
import { href, wantsConnect } from '../router';
import CardGrid from '../ui/CardGrid.svelte';
import GroupHeading from '../ui/GroupHeading.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import DataUsageCard from './DataUsageCard.svelte';
import FailoverCard from './FailoverCard.svelte';
import UplinkPriorityCard from './UplinkPriorityCard.svelte';
import USBTetherCard from './USBTetherCard.svelte';
import WANCard from './WANCard.svelte';
import WiFi from './WiFi.svelte';

// Internet: every way the router gets online. WiFi uplinks first (the travel case), then the
// Ethernet WAN, USB tethering and failover two per row (the WAN form needs the width), then
// the data usage. Connect to WiFi is a dialog; `#/internet?connect` opens it whenever the URL carries it.
let connectOpen = $state(false);

$effect(() => {
  if (!wantsConnect(page.url.hash)) return;
  connectOpen = true;
  void goto(href('/internet'), { replace: true, reset: false });
});
</script>

<div class="flex flex-col gap-6">
  <PageHeader title={m.nav_internet()} description={m.internet_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" onclick={() => (connectOpen = true)}>
        <Wifi aria-hidden="true" />{m.wifi_connect()}
      </Button>
    {/snippet}
  </PageHeader>
  <div class="flex flex-col gap-3">
    <GroupHeading level={2} label={m.internet_group_wifi()} />
    <WiFi part="uplink" bind:connectOpen />
  </div>
  <div class="flex flex-col gap-3">
    <GroupHeading level={2} label={m.internet_group_uplinks()} />
    <CardGrid cols={2}>
      <WANCard />
      <USBTetherCard />
      <UplinkPriorityCard />
      <FailoverCard />
    </CardGrid>
  </div>
  <div class="flex flex-col gap-3">
    <GroupHeading level={2} label={m.internet_group_usage()} />
    <div class="flex flex-col gap-6"><DataUsageCard /></div>
  </div>
</div>
