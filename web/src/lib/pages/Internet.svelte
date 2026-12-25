<script lang="ts">
import Wifi from '@lucide/svelte/icons/wifi';
import Button from '#lib/components/ui/button/button.svelte';
import { goto } from '$app/navigation';
import { page } from '$app/state';
import { activeNetwork, captiveCardVisible } from '../captive';
import { dashboardEvents } from '../dashboard-events.svelte';
import { createKillSwitchEffect } from '../kill-switch.svelte';
import { m } from '../paraglide/messages.js';
import { href, wantsConnect } from '../router';
import PageHeader from '../ui/PageHeader.svelte';
import CaptivePortalCard from './CaptivePortalCard.svelte';
import WiFi from './WiFi.svelte';

// Internet: every way the router gets online in one list, and beside it the WiFi networks it knows.
// Connect to WiFi is a dialog; `#/internet?connect` opens it whenever the URL carries it.
let connectOpen = $state(false);
const killSwitch = createKillSwitchEffect();
const connectivity = $derived(dashboardEvents.connectivity);
const login = $derived(connectivity.data && captiveCardVisible(connectivity.data));

$effect(() => {
  if (!wantsConnect(page.url.hash)) return;
  connectOpen = true;
  void goto(href('/internet'), { replace: true, reset: false });
});
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_internet()} description={m.internet_description()}>
    {#snippet actions()}
      <Button variant={login ? 'outline' : 'default'} size="sm" type="button" onclick={() => (connectOpen = true)}>
        <Wifi aria-hidden="true" />{m.wifi_connect()}
      </Button>
    {/snippet}
  </PageHeader>
  <!-- Joining a hotel network ends here, so its login is here too. -->
  {#if connectivity.data && login}
    <CaptivePortalCard info={connectivity.data} refresh={connectivity.retry}
      network={activeNetwork(dashboardEvents.uplinks.data)} lanBlocked={killSwitch.value === 'blocks'} />
  {/if}
  <WiFi part="uplink" bind:connectOpen />
</div>
