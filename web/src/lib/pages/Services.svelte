<script lang="ts">
import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
import ExternalLink from '@lucide/svelte/icons/external-link';
import Button from '#lib/components/ui/button/button.svelte';
import * as DropdownMenu from '#lib/components/ui/dropdown-menu';
import { fetchAdGuard } from '../api/adguard';
import {
  type CatalogAction,
  type CatalogItem,
  changeCatalog,
  fetchCatalog,
  luciUrl,
  sizeMiB,
} from '../api/catalog';
import {
  getGetAdGuardQueryKey,
  getGetServicesCatalogQueryKey,
  getGetSqmQueryKey,
} from '../api/gen';
import { fetchSQM } from '../api/sqm';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, invalidate, loadView } from '../query';
import { href } from '../router';
import Columns from '../ui/Columns.svelte';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import ServiceRow from '../ui/ServiceRow.svelte';
import Status from '../ui/Status.svelte';

// Every optional service at a glance: installed ones first (state and one action), then the
// ones that can be installed. Services with a page here open it; the others open LuCI.
const adguard = apiQuery(() => getGetAdGuardQueryKey(), fetchAdGuard, 10000);
const catalog = apiQuery(() => getGetServicesCatalogQueryKey(), fetchCatalog);
const sqm = apiQuery(
  () => getGetSqmQueryKey(),
  fetchSQM,
  undefined,
  () => catalog.data?.entries?.some((it) => it.id === 'sqm' && it.installed) ?? false,
);
const confirm = createConfirm();

const catalogMutation = apiMutation({
  fn: ({ item, action }: { item: CatalogItem; action: CatalogAction }) =>
    changeCatalog(item.id, action),
  toastId: 'catalog',
  progress: ({ item, action }) =>
    action === 'install' ? m.catalog_installing({ name: name(item) }) : m.catalog_applying(),
  success: (_data, { item }) => m.catalog_done({ name: name(item) }),
  invalidate: ({ item }) =>
    item.id === 'sqm'
      ? [getGetServicesCatalogQueryKey(), getGetSqmQueryKey()]
      : [getGetServicesCatalogQueryKey()],
  onError: (_err, { item }) => {
    void invalidate(
      ...(item.id === 'sqm'
        ? [getGetServicesCatalogQueryKey(), getGetSqmQueryKey()]
        : [getGetServicesCatalogQueryKey()]),
    );
  },
});
const busy = $derived(catalogMutation.isPending);

const names: Record<string, () => string> = {
  sqm: m.catalog_sqm,
  cloudflared: m.catalog_cloudflared,
  vnstat: m.catalog_vnstat,
  watchcat: m.catalog_watchcat,
  speedtest: m.catalog_speedtest,
};
const about: Record<string, () => string> = {
  sqm: m.catalog_sqm_about,
  cloudflared: m.catalog_cloudflared_about,
  vnstat: m.catalog_vnstat_about,
  watchcat: m.catalog_watchcat_about,
  speedtest: m.catalog_speedtest_about,
};
const name = (it: CatalogItem) => names[it.id]?.() ?? it.id;
const installed = $derived((catalog.data?.entries ?? []).filter((it) => it.installed));
const available = $derived((catalog.data?.entries ?? []).filter((it) => !it.installed));

function question(it: CatalogItem, action: CatalogAction) {
  const n = name(it);
  switch (action) {
    case 'install':
      return {
        title: m.catalog_install_title({ name: n }),
        description: m.catalog_install_confirm({
          size: sizeMiB(it.size_bytes),
          packages: (it.packages ?? []).join(', '),
        }),
        action: m.catalog_install(),
      };
    case 'remove':
      return {
        title: m.catalog_remove_title({ name: n }),
        description: m.catalog_remove_confirm(),
        action: m.catalog_remove(),
        tone: 'danger' as const,
      };
    case 'off':
      return {
        title: m.catalog_off_title({ name: n }),
        description: m.catalog_off_confirm(),
        action: m.catalog_turn_off(),
        tone: 'danger' as const,
      };
    default:
      return undefined;
  }
}

async function run(it: CatalogItem, action: CatalogAction) {
  if (busy) return;
  const q = question(it, action);
  if (q && !(await confirm.ask(q))) return;
  catalogMutation.mutate({ item: it, action });
}
</script>

{#snippet catalogStatus(it: CatalogItem)}
  {#if it.running_supported}
    <Status kind={it.running ? 'ok' : 'neutral'}>{it.running ? m.catalog_running() : m.catalog_stopped()}</Status>
  {:else if it.id === 'sqm' && sqm.data}
    <Status kind={sqm.data.enabled ? 'ok' : 'neutral'}>{sqm.data.enabled ? m.topology_on() : m.topology_off()}</Status>
  {:else if it.autostart_supported}
    <span class="text-sm text-muted-foreground">{it.autostart ? m.catalog_autostart_on() : m.catalog_autostart_off()}</span>
  {:else}
    <Status kind="ok">{it.built_in ? m.catalog_built_in() : m.catalog_installed()}</Status>
  {/if}
{/snippet}

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_services()} description={m.services_description()} />

  <Columns>
    {#snippet first()}
      <Section title={m.services_installed()} description={m.services_installed_description()}>
        <ul class="divide-y divide-border">
          <ServiceRow title={m.adguard_title()} description={m.adguard_about()}>
            {#snippet status()}
              <LoadState {...loadView(adguard)}>
                {#if adguard.data}
                  {#if !adguard.data.installed}
                    <Status kind="neutral">{m.adguard_state_absent()}</Status>
                  {:else if adguard.data.running}
                    <Status kind="ok">{m.adguard_state_running()}</Status>
                  {:else}
                    <Status kind="warn">{m.adguard_state_stopped()}</Status>
                  {/if}
                {/if}
              </LoadState>
            {/snippet}
            {#snippet actions()}
              <Button variant="outline" size="sm" href={href('/services/adguard')}>{adguard.data && !adguard.data.installed ? m.adguard_install() : m.services_configure()}</Button>
            {/snippet}
          </ServiceRow>
          {#each installed as it (it.id)}
            <ServiceRow title={name(it)} description={about[it.id]?.()}>
              {#snippet status()}{@render catalogStatus(it)}{/snippet}
              {#snippet actions()}
                {#if it.id === 'sqm'}
                  <Button variant="outline" size="sm" href={href('/services/sqm')}>{m.services_configure()}</Button>
                {:else if it.luci_path}
                  <Button variant="outline" size="sm" href={luciUrl(window.location, it.luci_path)} target="_blank" rel="noopener">{m.catalog_luci()}<ExternalLink aria-hidden="true" /></Button>
                {/if}
                {#if it.autostart_supported || !it.built_in}
                  <DropdownMenu.Root>
                    <DropdownMenu.Trigger>
                      {#snippet child({ props })}
                        <Button {...props} variant="ghost" size="icon-sm" aria-label={m.table_row_menu({ name: name(it) })} disabled={busy}>
                          <EllipsisVertical aria-hidden="true" size={16} />
                        </Button>
                      {/snippet}
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Content align="end">
                      {#if it.autostart_supported}
                        <DropdownMenu.Item onSelect={() => run(it, it.autostart ? 'off' : 'on')}>{it.autostart ? m.catalog_turn_off() : m.catalog_turn_on()}</DropdownMenu.Item>
                      {/if}
                      {#if !it.built_in}
                        <DropdownMenu.Separator />
                        <DropdownMenu.Item variant="destructive" onSelect={() => run(it, 'remove')}>{m.catalog_remove()}</DropdownMenu.Item>
                      {/if}
                    </DropdownMenu.Content>
                  </DropdownMenu.Root>
                {/if}
              {/snippet}
            </ServiceRow>
          {/each}
        </ul>
      </Section>
    {/snippet}
    {#snippet second()}
      <Section title={m.services_available()} description={m.catalog_intro()}>
        <LoadState {...loadView(catalog)}>
          {#if catalog.data?.busy}<Status kind="warn">{m.catalog_err_busy()}</Status>{/if}
          {#if catalog.data && available.length === 0}
            <p class="text-sm text-muted-foreground">{m.services_all_installed()}</p>
          {/if}
          <ul class="divide-y divide-border">
            {#each available as it (it.id)}
              <ServiceRow title={name(it)} description={about[it.id]?.()}>
                {#snippet actions()}
                  <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => run(it, 'install')}>{m.catalog_install_size({ size: sizeMiB(it.size_bytes) })}</Button>
                {/snippet}
              </ServiceRow>
            {/each}
          </ul>
        </LoadState>
      </Section>
    {/snippet}
  </Columns>
</div>

<ConfirmDialog {confirm} />
