<script lang="ts">
import { m } from '../paraglide/messages.js';
import Columns from '../ui/Columns.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import DiagnosticsCard from './DiagnosticsCard.svelte';
import NetworkInterfacesCard from './NetworkInterfacesCard.svelte';
import WakeOnLanCard from './WakeOnLanCard.svelte';
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_network_diagnostics()} description={m.network_diagnostics_description()} />
  <Columns>
    {#snippet first()}
    <DiagnosticsCard />
    {/snippet}
    {#snippet second()}
    <WakeOnLanCard />
    {/snippet}
  </Columns>
  <NetworkInterfacesCard />
</div>
