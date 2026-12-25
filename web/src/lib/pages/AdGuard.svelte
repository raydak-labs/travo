<script lang="ts">
import ExternalLink from '@lucide/svelte/icons/external-link';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import { type AdGuardAction, adguardUrl, changeAdGuard, fetchAdGuard } from '../api/adguard';
import { getGetAdGuardQueryKey } from '../api/gen';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import Columns from '../ui/Columns.svelte';
import HeaderToggle from '../ui/HeaderToggle.svelte';
import InfoTip from '../ui/InfoTip.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import AdGuardTopologyCard from './AdGuardTopologyCard.svelte';
import DoHCard from './DoHCard.svelte';

const request = new AbortController();
const adguard = apiQuery(() => getGetAdGuardQueryKey(), fetchAdGuard, 10000);
let pending = $state<AdGuardAction>();
onDestroy(() => {
  request.abort();
});

async function change(action: AdGuardAction, enabled: boolean) {
  if (pending) return;
  pending = action;
  notify.progress(action === 'install' ? m.adguard_installing() : m.adguard_applying(), 'adguard');
  const result = await changeAdGuard(action, enabled, request.signal);
  if (request.signal.aborted) {
    notify.dismiss('adguard');
    return;
  }
  pending = undefined;
  if ('error' in result) notify.error(result.error, 'adguard');
  else notify.success(m.adguard_done(), 'adguard');
  await invalidate(getGetAdGuardQueryKey());
}

const proxy = adguardUrl(window.location);
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.adguard_title()} description={m.adguard_page_description()}>
    {#snippet actions()}
      {#if adguard.data?.installed}
        {@const st = adguard.data}
        <HeaderToggle
          id="adguard-running"
          label={m.adguard_title()}
          hideLabel
          status={st.busy ? m.adguard_busy() : st.running ? m.adguard_state_running() : m.adguard_state_stopped()}
          kind={st.busy ? 'info' : st.running ? 'ok' : 'warn'}
          checked={st.running}
          disabled={pending !== undefined || st.busy || (st.topology === 'expert' && st.running)}
          onchange={(on) => void change('service', on)}
        />
      {/if}
      {#if adguard.data?.running && adguard.data.loopback}
        <Button variant="ghost" size="sm" href={proxy} target="_blank" rel="noopener">{m.adguard_open()}<ExternalLink aria-hidden="true" /></Button>
      {/if}
    {/snippet}
  </PageHeader>
  <Columns>
    {#snippet first()}
      <Section
        title={m.adguard_dns_title()}
        description={adguard.data?.installed
          ? [m.adguard_version({ version: adguard.data.version }), adguard.data.config_error ? m.adguard_err_config() : '', adguard.data.migration_failed ? m.adguard_migration_failed() : ''].filter(Boolean).join(' · ')
          : undefined}
      >
        <LoadState {...loadView(adguard)}>
          {#if adguard.data}
            {@const st = adguard.data}
            {#if st.fail_open_since}
              <Notice tone="danger" title={m.adguard_fail_open_title()} class="sm:flex-col sm:items-start sm:[&_[data-slot=alert-action]]:pl-6.5">
                {m.adguard_fail_open_body()}
                {#snippet actions()}
                  <Button variant="outline" size="sm" type="button" disabled={pending !== undefined} onclick={() => change('dns', true)}>{m.adguard_reenable()}</Button>
                {/snippet}
              </Notice>
            {/if}
            {#if !st.installed}
              <div class="flex items-center gap-1">
                <p class="text-sm text-muted-foreground">{m.adguard_absent_short()}</p>
                <InfoTip topic={m.adguard_title()} text={m.adguard_absent_body()} />
              </div>
              <Button variant="outline" size="sm" type="button" class="self-start" disabled={pending !== undefined} onclick={() => change('install', true)}>{m.adguard_install()}</Button>
            {:else}
              <div>
                {#if st.topology !== 'expert'}
                  <SettingsRow
                    label={m.adguard_default_dns_label()}
                    for="adguard-default-dns"
                    description={st.running ? m.adguard_default_dns_help() : m.adguard_default_dns_needs_running()}
                  >
                    {#snippet control()}
                      <Switch
                        id="adguard-default-dns"
                        bind:checked={() => st.default_dns, (on) => void change('dns', on)}
                        disabled={pending !== undefined || st.busy || !st.running}
                      />
                    {/snippet}
                  </SettingsRow>
                {/if}
              </div>
            {/if}
          {/if}
        </LoadState>
        <!-- Outside LoadState, which remounts its children when a poll fails: this row owns the guarded change. -->
        {#if adguard.data && (adguard.data.running || adguard.data.topology === 'expert')}
          {@const st = adguard.data}
          <div class={st.topology === 'expert' ? '' : 'border-t border-border pt-4'}>
            <AdGuardTopologyCard expert={st.topology === 'expert'} hosts={st.topology_hosts ?? []} busy={st.busy}
              refresh={() => void invalidate(getGetAdGuardQueryKey())} />
          </div>
        {/if}
      </Section>
    {/snippet}
    {#snippet second()}
      {#if adguard.data?.running && adguard.data.topology !== 'expert'}
        <DoHCard />
      {/if}
    {/snippet}
  </Columns>
</div>
