<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import type { DashboardUplink, Sta } from '../api/gen';
import { m } from '../paraglide/messages.js';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { bandLabel, signalLabel } from '../wifi';
import WiFiStaStatus from './WiFiStaStatus.svelte';

// Every STA the router uses now with its status; Disconnect only on rows marked `uplink`, the STAs
// it disables (the caller confirms first).
// `live` is the uplink's address and signal from the dashboard stream.
let {
  stas,
  live,
  busy,
  disconnect,
}: {
  stas: Sta[];
  live?: DashboardUplink;
  busy: boolean;
  disconnect: (sta: Sta) => void;
} = $props();

function facts(sta: Sta): string | undefined {
  if (!sta.uplink || !sta.associated || !live) return undefined;
  const parts = [
    live.ipv4,
    live.band ? bandLabel(live.band) : undefined,
    live.signal_dbm == null ? undefined : signalLabel(live.signal_dbm),
  ];
  return parts.filter(Boolean).join(' · ') || undefined;
}
</script>

{#if stas.length === 0}
  <div><Status kind="neutral">{m.wifi_no_uplink()}</Status></div>
{:else}
  <div>
    {#each stas as sta (sta.section)}
      <SettingsRow label={sta.ssid} description={busy && sta.uplink ? m.wifi_disconnect_busy() : facts(sta)}>
        {#snippet control()}
          <WiFiStaStatus associated={sta.associated} />
          {#if sta.uplink}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => disconnect(sta)}>
              {m.wifi_disconnect_action()}
            </Button>
          {/if}
        {/snippet}
      </SettingsRow>
    {/each}
  </div>
{/if}
