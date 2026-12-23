<script lang="ts">
import WifiFull from '@lucide/svelte/icons/wifi';
import WifiHigh from '@lucide/svelte/icons/wifi-high';
import WifiLow from '@lucide/svelte/icons/wifi-low';
import { signalLevel } from '../wifi';

// WiFi strength as arcs; the dBm value beside it is the text alternative.
let { dbm, class: className = 'size-4' }: { dbm: number | null | undefined; class?: string } =
  $props();
const Icon = $derived(
  dbm == null ? WifiFull : { strong: WifiFull, fair: WifiHigh, weak: WifiLow }[signalLevel(dbm)],
);
</script>

<!-- The faint full icon keeps the missing arcs visible, so a weak signal reads as weak. -->
<span aria-hidden="true" class="relative inline-flex shrink-0 {className}">
  <WifiFull class="absolute inset-0 size-full opacity-25" />
  <Icon class="absolute inset-0 size-full" />
</span>
