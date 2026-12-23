<script lang="ts">
import { fetchDataUsage } from '../api/data-usage';
import { getGetDataUsageQueryKey } from '../api/gen';
import { usageSummary } from '../data-usage';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import { href } from '../router';
import LinkRow from '../ui/LinkRow.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';

// One line on the Internet page: what the budget says now, and the way to the Data usage page.
const loader = apiQuery(() => getGetDataUsageQueryKey(), fetchDataUsage);
const line = $derived(loader.data && usageSummary(loader.data));
</script>

<Section title={m.usage_title()}>
  <div>
    <LinkRow href={href('/internet/usage')} label={m.usage_billing()} description={line?.text} kind={line?.kind}>
      {#snippet control()}
        {#if loader.isError}<LoadState {...loadView(loader)}><span></span></LoadState>{/if}
      {/snippet}
    </LinkRow>
  </div>
</Section>
