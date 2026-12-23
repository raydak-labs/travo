<script lang="ts">
import Download from '@lucide/svelte/icons/download';
import ExternalLink from '@lucide/svelte/icons/external-link';
import LogIn from '@lucide/svelte/icons/log-in';
import LogOut from '@lucide/svelte/icons/log-out';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import { getGetTailscaleQueryKey } from '../api/gen';
import {
  fetchTailscale,
  tailscaleActivity,
  tailscaleCanChange,
  tailscalePhase,
} from '../api/tailscale';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { createTailscaleControl } from '../tailscale-control.svelte';
import Columns from '../ui/Columns.svelte';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import HeaderToggle from '../ui/HeaderToggle.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import TailscaleExitNodes from './TailscaleExitNodes.svelte';
import TailscaleOptions from './TailscaleOptions.svelte';
import { tailscaleChip } from './tailscale-states';

const ts = apiQuery(() => getGetTailscaleQueryKey(), fetchTailscale, 10000);
const confirm = createConfirm();
const control = createTailscaleControl(() => invalidate(getGetTailscaleQueryKey()));
const { change } = control;
onDestroy(() => {
  control.stop();
});

async function logout() {
  const ok = await confirm.ask({
    title: m.tailscale_logout_title(),
    description: m.tailscale_logout_body(),
    action: m.tailscale_logout(),
    tone: 'danger',
  });
  if (ok) void change('logout');
}
</script>

{#snippet overview()}
  <LoadState {...loadView(ts)}>
    {#if ts.data}
      {@const st = ts.data}
      {@const phase = tailscalePhase(st)}
      {#if st.installed && st.prefs.accept_dns}
        <Notice tone="danger">{m.tailscale_accept_dns_warning()}</Notice>
      {/if}
      {#if !st.installed}
        <Section title={m.tailscale_about_title()} description={m.tailscale_absent_body()} />
      {:else if !st.running}
        <Section title={m.tailscale_state_off()} description={m.tailscale_off_body({ version: st.version })} />
      {:else if phase === 'login' && st.auth_url}
        <Section title={m.tailscale_login()} description={m.tailscale_login_body()}>
          {#snippet actions()}
            <Button size="sm" href={st.auth_url} target="_blank" rel="noopener noreferrer">{m.tailscale_open_login()}<ExternalLink aria-hidden="true" /></Button>
          {/snippet}
        </Section>
      {:else if phase === 'connected'}
        <Section title={m.tailscale_device_title()} description={m.tailscale_version({ version: st.version })}>
          <div>
            <SettingsRow label={m.tailscale_name()}>
              {#snippet control()}<span class="text-sm break-all">{st.self.dns_name.replace(/\.$/, '') || st.self.host_name}</span>{/snippet}
            </SettingsRow>
            <SettingsRow label={m.tailscale_addresses()}>
              {#snippet control()}<span class="font-mono text-sm break-all">{(st.self.ips ?? []).join(', ')}</span>{/snippet}
            </SettingsRow>
            {#if st.magic_dns.enabled}
              <SettingsRow label={m.tailscale_magic_dns()}>
                {#snippet control()}<span class="text-sm break-all">{st.magic_dns.suffix}</span>{/snippet}
              </SettingsRow>
            {/if}
          </div>
        </Section>
      {/if}
    {/if}
  </LoadState>
{/snippet}

<div class="flex flex-col gap-8">
  <PageHeader title={m.tailscale_title()} description={m.tailscale_page_description()}>
    {#snippet actions()}
      {#if ts.data}
        {@const st = ts.data}
        {@const phase = tailscalePhase(st)}
        {#if !st.installed || st.install_unfinished}
          <Button variant="outline" size="sm" type="button" disabled={control.pending !== undefined || tailscaleActivity(st) === 'running'} onclick={() => change('install')}><Download aria-hidden="true" />{st.installed ? m.tailscale_finish_install() : m.tailscale_install()}</Button>
        {/if}
        {#if st.installed}
          {@const chip = tailscaleChip(st)}
          <HeaderToggle id="tailscale-running" label={m.tailscale_title()} hideLabel
            status={chip.label} kind={chip.kind}
            checked={st.running} disabled={control.pending !== undefined || !tailscaleCanChange(st)} onchange={(on) => void change(on ? 'on' : 'off')} />
          {#if st.running}
            {#if phase === 'connected'}
              <Button variant="outline" size="sm" type="button" disabled={control.pending !== undefined || !tailscaleCanChange(st)} onclick={logout}><LogOut aria-hidden="true" />{m.tailscale_logout()}</Button>
            {:else if phase === 'login' || phase === 'off'}
              <Button variant="outline" size="sm" type="button" disabled={control.pending !== undefined || !tailscaleCanChange(st)} onclick={() => change('login')}><LogIn aria-hidden="true" />{phase === 'login' ? m.tailscale_login() : m.tailscale_connect()}</Button>
            {/if}
          {/if}
        {/if}
      {/if}
    {/snippet}
  </PageHeader>

  {#if ts.data && tailscalePhase(ts.data) === 'connected'}
    {@const st = ts.data}
    {@const locked = control.pending !== undefined || !tailscaleCanChange(st)}
    <Columns>
      {#snippet first()}
        {@render overview()}
        <TailscaleOptions status={st} disabled={locked} onchange={(settings) => change('settings', settings)} refresh={() => invalidate(getGetTailscaleQueryKey())} />
      {/snippet}
      {#snippet second()}
        <TailscaleExitNodes status={st} disabled={locked} {confirm} onchange={(settings) => change('settings', settings)} />
      {/snippet}
    </Columns>
  {:else}
    {@render overview()}
  {/if}
</div>

<ConfirmDialog {confirm} />
