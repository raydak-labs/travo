<script lang="ts">
import { m } from '../paraglide/messages.js';
import Columns from '../ui/Columns.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import SystemButtonsCard from './SystemButtonsCard.svelte';
// Each card is its own chunk; the page shell stays small.
import SystemLEDsCard from './SystemLEDsCard.svelte';
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_system_hardware()} description={m.system_leds_description()} />
  <Columns>
    {#snippet first()}
      <SystemLEDsCard />
    {/snippet}
    {#snippet second()}
      <SystemButtonsCard />
    {/snippet}
  </Columns>
</div>
