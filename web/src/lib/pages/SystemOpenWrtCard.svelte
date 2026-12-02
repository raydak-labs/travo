<script lang="ts">
import ChevronRight from '@lucide/svelte/icons/chevron-right';
import ExternalLink from '@lucide/svelte/icons/external-link';
import Button from '#lib/components/ui/button/button.svelte';
import * as Collapsible from '#lib/components/ui/collapsible';
import type { OpenWrtCheck } from '../api/gen';
import { getOpenWrtUpdatesQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import {
  attendedSysupgradeURL,
  fetchOpenWrtUpdates,
  runOpenWrtCheck,
} from '../api/openwrt-updates';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

const last = apiQuery(() => getOpenWrtUpdatesQueryKey(), fetchOpenWrtUpdates);
let fresh = $state<OpenWrtCheck>();
let busy = $state(false);
const result = $derived(fresh ?? last.data);
// The link names this host: LuCI listens next to Travo (server rendering has no location).
const luci = typeof window === 'undefined' ? '' : attendedSysupgradeURL(window.location);

async function check(refreshLists: boolean) {
  if (busy) return;
  busy = true;
  const outcome = await runOpenWrtCheck(refreshLists);
  busy = false;
  if ('error' in outcome) {
    notify.error(outcome.error);
    return;
  }
  fresh = outcome.result;
  const r = outcome.result;
  notify.success(r.in_series || r.next_series ? m.osupdate_found() : m.osupdate_current());
}
</script>

{#snippet fact(label: string, value: string)}
  <SettingsRow {label}>{#snippet control()}<span class="text-sm">{value}</span>{/snippet}</SettingsRow>
{/snippet}

<Section title={m.osupdate_title()} description={m.osupdate_intro()}>
  {#snippet actions()}
    <Button variant="ghost" size="sm" href={luci} target="_blank" rel="noopener noreferrer">{m.osupdate_open_luci()}<ExternalLink aria-hidden="true" /></Button>
  {/snippet}
  <LoadState {...loadView(last)}>
    {#if result?.checked_at}
      <div class="border-t border-border">
        {@render fact(m.osupdate_running(), `${result.current} ${result.target}`)}
        {@render fact(m.osupdate_in_series(), result.in_series || m.osupdate_none())}
        {@render fact(m.osupdate_next_series(), result.next_series || m.osupdate_none())}
        <SettingsRow label={m.osupdate_packages()}>
          {#snippet control()}
            <div class="text-sm">
              {#if !result?.packages_read}
                {m.osupdate_packages_unread()}
              {:else if result.packages.length === 0}
                {result.lists_refreshed ? m.osupdate_packages_none() : m.osupdate_packages_none_stale()}
              {:else}
                <Collapsible.Root>
                  <Collapsible.Trigger type="button" class="inline-flex cursor-pointer items-center gap-1 rounded-sm underline-offset-4 hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&[data-state=open]>svg]:rotate-90"><ChevronRight aria-hidden="true" size={16} class="transition-transform" />{m.osupdate_packages_count({ count: result.packages.length })}</Collapsible.Trigger>
                  <Collapsible.Content>
                    <ul class="text-sm">
                      {#each result.packages as p (p.name)}
                        <li class="break-all"><span class="font-medium">{p.name}</span> <span class="text-muted-foreground">{p.installed} → {p.available}</span></li>
                      {/each}
                    </ul>
                  </Collapsible.Content>
                </Collapsible.Root>
              {/if}
            </div>
          {/snippet}
        </SettingsRow>
        {@render fact(m.osupdate_checked(), new Date(result.checked_at).toLocaleString())}
      </div>
    {:else}
      <div class="border-t border-border">{@render fact(m.osupdate_checked(), m.osupdate_never_short())}</div>
    {/if}
  </LoadState>
  {#snippet footer()}
    <Button variant="outline" type="button" disabled={busy} onclick={() => check(true)}>{m.osupdate_check_refresh()}</Button>
    <Button variant="default" type="button" disabled={busy} onclick={() => check(false)}>{m.osupdate_check()}</Button>
  {/snippet}
</Section>
