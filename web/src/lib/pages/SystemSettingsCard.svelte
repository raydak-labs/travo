<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import { FieldError } from '#lib/components/ui/field';
import Input from '#lib/components/ui/input/input.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import Textarea from '#lib/components/ui/textarea/textarea.svelte';
import { getGetSystemSettingsQueryKey } from '../api/gen';
import { fetchDeviceSettings, saveDeviceSettings, validHostname } from '../api/system-settings';
import { formFrom } from '../form.svelte';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

const loader = apiQuery(() => getGetSystemSettingsQueryKey(), fetchDeviceSettings);
let hostname = $state('');
let zonename = $state('');
let ntpEnabled = $state(true);
let servers = $state('');
let failure = $state<string>();

const dirty = $derived.by(() => {
  const s = loader.data?.settings;
  return (
    s !== undefined &&
    (hostname !== s.hostname ||
      zonename !== s.zonename ||
      ntpEnabled !== s.ntp.enabled ||
      servers !== s.ntp.servers.join('\n'))
  );
});

const formSync = formFrom(loader, (data) => {
  hostname = data.settings.hostname;
  zonename = data.settings.zonename;
  ntpEnabled = data.settings.ntp.enabled;
  servers = data.settings.ntp.servers.join('\n');
});

const saveMutation = apiMutation({
  fn: (vars: Parameters<typeof saveDeviceSettings>) => saveDeviceSettings(...vars),
  success: () => m.settings_saved(),
  invalidate: [getGetSystemSettingsQueryKey()],
  invalidateOnError: true,
  onSuccess: () => formSync.refill(),
});
const busy = $derived(saveMutation.isPending);

function save(event: SubmitEvent) {
  event.preventDefault();
  const current = loader.data?.settings;
  if (!current || busy) return;
  if (!validHostname(hostname.trim())) {
    failure = m.settings_hostname_invalid();
    return;
  }
  if (!loader.data?.zonenames.includes(zonename) && zonename !== current.zonename) {
    failure = m.settings_zone_invalid();
    return;
  }
  failure = undefined;
  formSync.keep();
  saveMutation.mutate([current, { hostname, zonename, ntpEnabled, servers }]);
}
const formId = $props.id();
</script>

<Section title={m.settings_title()} footerOpen={dirty || busy}>
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      <form id={formId} onsubmit={save}>
        <SettingsRow label={m.settings_hostname()} for="{formId}-hostname">
          {#snippet control()}
            <Input id="{formId}-hostname" class="w-64" bind:value={hostname} required maxlength={63} autocomplete="off" spellcheck={false} disabled={busy} />
          {/snippet}
        </SettingsRow>
        <SettingsRow label={m.settings_zone()} for="{formId}-zone" description={m.settings_zone_hint()}>
          {#snippet control()}
            <Input id="{formId}-zone" class="w-64" bind:value={zonename} list="travo-zonenames" required autocomplete="off" spellcheck={false} disabled={busy} />
            <datalist id="travo-zonenames">
              {#each loader.data?.zonenames ?? [] as zone (zone)}<option value={zone}></option>{/each}
            </datalist>
          {/snippet}
        </SettingsRow>
        <SettingsRow label={m.settings_ntp()} for="{formId}-ntp">
          {#snippet control()}
            <Switch id="{formId}-ntp" bind:checked={ntpEnabled} disabled={busy} />
          {/snippet}
        </SettingsRow>
        {#if ntpEnabled}
          <SettingsRow top label={m.settings_ntp_servers()} for="{formId}-servers" description={m.settings_ntp_servers_hint()}>
            {#snippet control()}
              <Textarea id="{formId}-servers" bind:value={servers} rows={3} spellcheck={false} disabled={busy} class="w-64 font-mono text-sm" />
            {/snippet}
          </SettingsRow>
        {/if}
        {#if failure}
          <FieldError>{failure}</FieldError>
        {/if}
      </form>
    {/if}
  </LoadState>
  {#snippet footer()}
    <Button variant="default" type="submit" form={formId} disabled={busy}>{m.settings_save()}</Button>
  {/snippet}
</Section>
