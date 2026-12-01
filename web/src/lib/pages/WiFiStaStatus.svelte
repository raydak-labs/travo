<script lang="ts">
import type { Sta } from '../api/gen';
import { m } from '../paraglide/messages.js';
import Status from '../ui/Status.svelte';

// Whether an uplink STA is associated; null means the carrier could not be read.
let { associated }: { associated: Sta['associated'] } = $props();
</script>

{#if associated === null}
  <Status kind="neutral">{m.wifi_unknown()}</Status>
{:else if associated}
  <Status kind="ok">{m.wifi_connected()}</Status>
{:else}
  <Status kind="warn">{m.wifi_not_connected()}</Status>
{/if}
