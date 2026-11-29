<script lang="ts">
import Button from '$lib/components/ui/button/button.svelte';
import type { Sta } from '../api/gen';
import { m } from '../paraglide/messages.js';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import WiFiStaStatus from './WiFiStaStatus.svelte';

// The STAs the router uses now. Only the managed uplink (`uplink`) offers Disconnect, the only
// STA it disables; a STA made outside Travo shows its SSID and status (the caller confirms first).
let { stas, busy, disconnect }: { stas: Sta[]; busy: boolean; disconnect: (sta: Sta) => void } =
  $props();
</script>

{#if stas.length === 0}
  <div><Status kind="neutral">{m.wifi_no_uplink()}</Status></div>
{:else}
  <div>
    {#each stas as sta (sta.section)}
      <SettingsRow label={sta.ssid} description={busy && sta.uplink ? m.wifi_disconnect_busy() : undefined}>
        {#snippet control()}
          <WiFiStaStatus associated={sta.associated} />
          {#if sta.uplink}
            <Button variant="destructive" size="sm" type="button" disabled={busy} onclick={() => disconnect(sta)}>
              {m.wifi_disconnect_action()}
            </Button>
          {/if}
        {/snippet}
      </SettingsRow>
    {/each}
  </div>
{/if}
