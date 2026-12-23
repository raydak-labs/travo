<script lang="ts">
import Wifi from '@lucide/svelte/icons/wifi';
import Button from '#lib/components/ui/button/button.svelte';
import { goto } from '$app/navigation';
import { page } from '$app/state';
import { m } from '../paraglide/messages.js';
import { href, wantsConnect } from '../router';
import Columns from '../ui/Columns.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import DataUsageCard from './DataUsageCard.svelte';
import UplinkPriorityCard from './UplinkPriorityCard.svelte';
import USBTetherCard from './USBTetherCard.svelte';
import WANCard from './WANCard.svelte';
import WiFi from './WiFi.svelte';

// Internet: every way the router gets online. First column: the WiFi uplink (the travel case) and the
// data used; second: which uplink wins, failover and the other uplinks. Connect to WiFi is a dialog;
// `#/internet?connect` opens it whenever the URL carries it.
let connectOpen = $state(false);

$effect(() => {
  if (!wantsConnect(page.url.hash)) return;
  connectOpen = true;
  void goto(href('/internet'), { replace: true, reset: false });
});
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_internet()} description={m.internet_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" onclick={() => (connectOpen = true)}>
        <Wifi aria-hidden="true" />{m.wifi_connect()}
      </Button>
    {/snippet}
  </PageHeader>
  <Columns>
    {#snippet first()}
    <WiFi part="uplink" bind:connectOpen />
    <DataUsageCard />
    {/snippet}
    {#snippet second()}
    <UplinkPriorityCard />
    <WANCard />
    <USBTetherCard />
    {/snippet}
  </Columns>
</div>
