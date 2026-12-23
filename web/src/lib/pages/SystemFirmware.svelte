<script lang="ts">
import { m } from '../paraglide/messages.js';
import Columns from '../ui/Columns.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import SystemFactoryResetCard from './SystemFactoryResetCard.svelte';
import SystemFirmwareCard from './SystemFirmwareCard.svelte';
import SystemOpenWrtCard from './SystemOpenWrtCard.svelte';
import SystemUpdate from './SystemUpdate.svelte';

// Firmware: Travo updates, OpenWrt updates, flashing an image and, last, the factory reset.
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_system_firmware()} description={m.system_firmware_description()} />
  <Columns>
    {#snippet first()}
        <SystemUpdate />
        <SystemOpenWrtCard />
    {/snippet}
    {#snippet second()}
        <SystemFirmwareCard />
        <SystemFactoryResetCard />
    {/snippet}
  </Columns>
</div>
