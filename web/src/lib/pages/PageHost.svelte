<script lang="ts">
import { resource } from 'runed';
import LoadState from '../ui/LoadState.svelte';
import { errorMessage, type LoadStatus } from '../ui/load-status';
import type { PageImport } from './lazy';

// Keyed by route in App, so each route gets a fresh resource for its chunk.
let {
  load,
  props = {},
  onStatus,
}: {
  load: PageImport;
  props?: Record<string, unknown>;
  onStatus?: (status: LoadStatus) => void;
} = $props();

const page = resource.pre(
  () => load,
  (importer) => importer(),
);
const status = $derived<LoadStatus>(
  page.loading
    ? { state: 'loading' }
    : page.error
      ? { state: 'error', message: errorMessage(page.error) }
      : page.current
        ? { state: 'ready' }
        : { state: 'loading' },
);
const Page = $derived(page.current);

$effect(() => {
  onStatus?.(status);
});
</script>

<LoadState {status} retry={() => void page.refetch()}>
  {#if Page}
    <Page {...props} />
  {/if}
</LoadState>
