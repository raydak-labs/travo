<script lang="ts">
import { resource } from 'runed';
import LoadState from './LoadState.svelte';
import type { ComponentImport } from './lazy';
import { errorMessage, type LoadStatus } from './load-status';

let {
  load,
  props = {},
  onStatus,
}: {
  load: ComponentImport;
  props?: Record<string, unknown>;
  onStatus?: (status: LoadStatus) => void;
} = $props();

const chunk = resource.pre(
  () => load,
  (importer) => importer(),
);
const status = $derived<LoadStatus>(
  chunk.loading
    ? { state: 'loading' }
    : chunk.error
      ? { state: 'error', message: errorMessage(chunk.error) }
      : chunk.current
        ? { state: 'ready' }
        : { state: 'loading' },
);
const Loaded = $derived(chunk.current);

$effect(() => {
  onStatus?.(status);
});
</script>

<LoadState {status} retry={() => void chunk.refetch()}>
  {#if Loaded}
    <Loaded {...props} />
  {/if}
</LoadState>
