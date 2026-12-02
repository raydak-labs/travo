<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import { type DdnsRequest, type DdnsView, fetchDDNS, installDDNS, saveDDNS } from '../api/ddns';
import { getDdnsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { formFrom } from '../form.svelte';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getDdnsQueryKey(), fetchDDNS);
let form = $state<DdnsRequest>({
  enabled: false,
  service: '',
  domain: '',
  username: '',
  password: '',
});

const formSync = formFrom(
  () => (loader.data?.installed ? loader.data : undefined),
  (data) => {
    form = {
      enabled: data.enabled,
      service: data.service || (data.services ?? [])[0] || '',
      domain: data.domain,
      username: data.username,
      password: '',
    };
  },
);

const saved = {
  toastId: 'ddns',
  progress: () => m.ddns_applying(),
  invalidate: [getDdnsQueryKey()],
  onSuccess: () => formSync.refill(),
};
const save = apiMutation<DdnsRequest, { view: DdnsView }>({
  ...saved,
  fn: (form) => saveDDNS(form),
  success: () => m.ddns_saved(),
});
const install = apiMutation<void, { view: DdnsView }>({
  ...saved,
  fn: () => installDDNS(),
  success: () => m.ddns_installed(),
});
const busy = $derived(save.isPending || install.isPending);

function submit(event: SubmitEvent) {
  event.preventDefault();
  save.mutate(form);
}
const formId = $props.id();
</script>

<Section title={m.ddns_title()} description={m.ddns_intro()}>
  <LoadState {...loadView(loader)}>
    {#if loader.data && !loader.data.installed}
      <div class="flex flex-wrap items-center gap-3">
        <Status kind="neutral">{m.ddns_state_absent()}</Status>
        <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => install.mutate()}>
          {m.ddns_install()}
        </Button>
      </div>
      <p class="text-sm text-muted-foreground">{m.ddns_install_note()}</p>
    {:else if loader.data}
      {@const data = loader.data}
      <form id={formId} onsubmit={submit}>
        <SettingsRow label={m.ddns_enabled()} for="{formId}-on"
          description={data.registered_ip ? m.ddns_registered({ ip: data.registered_ip }) : undefined}>
          {#snippet control()}<Switch id="{formId}-on" bind:checked={form.enabled} disabled={busy} />{/snippet}
        </SettingsRow>
        <SettingsRow label={m.ddns_service()} for="{formId}-service">
          {#snippet control()}
            <SelectField id="{formId}-service" bind:value={form.service} disabled={busy} class="w-64"
              options={(data.services ?? []).map((s) => ({ value: s, label: s }))} />
          {/snippet}
        </SettingsRow>
        <SettingsRow label={m.ddns_domain()} for="{formId}-domain">
          {#snippet control()}<Input id="{formId}-domain" class="w-64" bind:value={form.domain} required maxlength={253} placeholder="trip.duckdns.org" autocomplete="off" spellcheck={false} disabled={busy} />{/snippet}
        </SettingsRow>
        <SettingsRow label={m.ddns_username()} for="{formId}-user">
          {#snippet control()}<Input id="{formId}-user" class="w-64" bind:value={form.username} maxlength={128} autocomplete="off" spellcheck={false} disabled={busy} />{/snippet}
        </SettingsRow>
        <SettingsRow label={m.ddns_password()} for="{formId}-pass">
          {#snippet control()}<Input id="{formId}-pass" class="w-64" type="password" bind:value={form.password} maxlength={128} autocomplete="new-password" required={!data.password_set} disabled={busy} placeholder={data.password_set ? m.wan_password_keep() : ''} />{/snippet}
        </SettingsRow>
      </form>
    {/if}
  </LoadState>
  {#snippet footer()}
    {#if loader.data?.installed}
      <Button variant="default" type="submit" form={formId} disabled={busy}>{m.ddns_save()}</Button>
    {/if}
  {/snippet}
</Section>
