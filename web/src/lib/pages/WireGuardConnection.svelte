<script lang="ts">
import type { TunnelStatus, List as VpnProfiles } from '../api/gen';
import { formatBytes, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import Section from '../ui/Section.svelte';
import Stat from '../ui/Stat.svelte';
import StatStrip from '../ui/StatStrip.svelte';
import { tunnelProfile } from '../vpn-tunnel.svelte';

// What the running tunnel uses and whether anything goes through it.
let {
  snapshot,
  profiles,
  stale,
}: { snapshot: TunnelStatus; profiles?: VpnProfiles; stale: boolean } = $props();

const profile = $derived.by(() => {
  const known = tunnelProfile(snapshot, profiles);
  if (known) return known.name;
  return snapshot.profile_id && profiles ? m.vpn_profile_deleted_name() : m.vpn_profile_unknown();
});
</script>

<Section title={m.vpn_connection()} bare>
  <div class={stale ? 'opacity-60' : ''}>
  <StatStrip>
    <Stat label={m.vpn_profile()}>
      {#snippet value()}{profile}{/snippet}
    </Stat>
    <Stat label={m.vpn_last_handshake()}>
      {#snippet value()}
        {snapshot.handshake_age_seconds === null
          ? m.vpn_handshake_none()
          : m.vpn_ago({ age: formatUptime(snapshot.handshake_age_seconds) })}
      {/snippet}
    </Stat>
    <Stat label={m.vpn_data()}>
      {#snippet value()}
        {#if snapshot.rx_bytes !== null && snapshot.tx_bytes !== null}
          <span class="whitespace-nowrap">↓ {formatBytes(snapshot.rx_bytes)}</span>
          <span class="whitespace-nowrap">↑ {formatBytes(snapshot.tx_bytes)}</span>
        {:else}–{/if}
      {/snippet}
      {#snippet detail()}{m.vpn_data_since()}{/snippet}
    </Stat>
    <Stat label={m.vpn_up_for()}>
      {#snippet value()}{snapshot.uptime_seconds === null ? '–' : formatUptime(snapshot.uptime_seconds)}{/snippet}
    </Stat>
  </StatStrip>
  </div>
</Section>
