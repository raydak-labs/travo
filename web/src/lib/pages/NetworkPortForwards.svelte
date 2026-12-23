<script lang="ts">
import { m } from '../paraglide/messages.js';
import PageHeader from '../ui/PageHeader.svelte';
import DDNSCard from './DDNSCard.svelte';
import PortForwardsCard from './PortForwardsCard.svelte';
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_network_port_forwards()} description={m.network_port_forwards_description()} />
  <PortForwardsCard />
  <DDNSCard />
</div>
