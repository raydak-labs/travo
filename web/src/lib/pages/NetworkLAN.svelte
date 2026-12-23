<script lang="ts">
import { m } from '../paraglide/messages.js';
import Columns from '../ui/Columns.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import DHCPServerCard from './DHCPServerCard.svelte';
import DNSNamesCard from './DNSNamesCard.svelte';
import IPv6Card from './IPv6Card.svelte';
import LANAddressCard from './LANAddressCard.svelte';

// LAN: the router's address, the DHCP pool inside it, IPv6 and the local DNS names, on one page.
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_network_lan()} description={m.network_lan_description()} />
  <Columns>
    {#snippet first()}
    <LANAddressCard />
    <DHCPServerCard />
    {/snippet}
    {#snippet second()}
    <IPv6Card />
    <DNSNamesCard />
    {/snippet}
  </Columns>
</div>
