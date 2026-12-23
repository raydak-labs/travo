<script lang="ts">
import Download from '@lucide/svelte/icons/download';
import Button from '#lib/components/ui/button/button.svelte';
import '../api/client';
import { getGetSystemInfoQueryKey } from '../api/gen';
import { downloadSystemBackup, fetchSystemInfo } from '../api/system';
import { formatBytes, formatLoad, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, loadView } from '../query';
import Columns from '../ui/Columns.svelte';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Stat from '../ui/Stat.svelte';
import StatStrip from '../ui/StatStrip.svelte';
import SystemSettingsCard from './SystemSettingsCard.svelte';

// The System overview: what this router is, its name and time, and the backup. Restart, the
// theme and Log out live in the header menu; access (tokens, keys, password) has its own page.
const info = apiQuery(() => getGetSystemInfoQueryKey(), fetchSystemInfo);
let backupPending = $state(false);

async function downloadBackup() {
  backupPending = true;
  try {
    await downloadSystemBackup();
  } catch {
    notify.error(m.system_backup_failed());
  } finally {
    backupPending = false;
  }
}

const used = (total: number, available: number) =>
  m.system_used_of({ used: formatBytes(total - available), total: formatBytes(total) });
</script>

{#snippet fact(value: string)}
  <LoadState {...loadView(info)}>
    {value}
  </LoadState>
{/snippet}

{#snippet text(value: string, mono = false)}
  <span class="text-sm {mono ? 'font-mono' : ''}">{value}</span>
{/snippet}

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_group_system()} description={m.system_device_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" disabled={backupPending} onclick={downloadBackup}>
        <Download aria-hidden="true" />{backupPending ? m.system_backup_pending() : m.system_backup_download()}
      </Button>
    {/snippet}
  </PageHeader>

  <StatStrip>
    <Stat label={m.system_model()}>{#snippet value()}{@render fact(info.data?.model ?? '')}{/snippet}</Stat>
    <Stat label={m.system_openwrt()}>{#snippet value()}{@render fact(info.data?.openwrt ?? '')}{/snippet}</Stat>
    <Stat label={m.system_uptime()}>{#snippet value()}{@render fact(info.data ? formatUptime(info.data.uptime_seconds) : '')}{/snippet}</Stat>
    <Stat label={m.system_app_version()}>{#snippet value()}{@render fact(info.data?.app.version ?? '')}{/snippet}</Stat>
  </StatStrip>

  <Columns>
    {#snippet first()}
      <SystemSettingsCard />
    {/snippet}
    {#snippet second()}
      <Section title={m.system_details()}>
        <LoadState {...loadView(info)}>
          {#if info.data}
            {@const d = info.data}
            <div>
              <SettingsRow label={m.system_revision()}>{#snippet control()}{@render text(d.revision)}{/snippet}</SettingsRow>
              <SettingsRow label={m.system_kernel()}>{#snippet control()}{@render text(d.kernel)}{/snippet}</SettingsRow>
              <SettingsRow label={m.system_load()}>{#snippet control()}{@render text(formatLoad(d.load))}{/snippet}</SettingsRow>
              <SettingsRow label={m.system_memory()}>{#snippet control()}{@render text(used(d.memory.total_bytes, d.memory.available_bytes))}{/snippet}</SettingsRow>
              <SettingsRow label={m.system_storage()}>{#snippet control()}{@render text(used(d.storage.total_bytes, d.storage.available_bytes))}{/snippet}</SettingsRow>
              <SettingsRow label={m.system_build_time()}>{#snippet control()}{@render text(d.app.build_time || '—')}{/snippet}</SettingsRow>
            </div>
          {/if}
        </LoadState>
      </Section>
    {/snippet}
  </Columns>
</div>
