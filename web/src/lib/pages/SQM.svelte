<script lang="ts">
import ExternalLink from '@lucide/svelte/icons/external-link';
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import { luciUrl } from '../api/catalog';
import { getGetSqmQueryKey, getListNetworkInterfacesQueryKey } from '../api/gen';
import { fetchInterfaces } from '../api/network-view';
import {
  fetchSQM,
  SQM_LINKLAYERS,
  SQM_QDISCS,
  SQM_SCRIPTS,
  type SQMSettings,
  saveSQM,
  sqmInterfaceOptions,
} from '../api/sqm';
import { formFrom } from '../form.svelte';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView, queryClient } from '../query';
import HeaderToggle from '../ui/HeaderToggle.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

const sqm = apiQuery(() => getGetSqmQueryKey(), fetchSQM);
const net = apiQuery(() => getListNetworkInterfacesQueryKey(), fetchInterfaces);

let form = $state<SQMSettings>({
  enabled: false,
  interface: 'eth1',
  download: 0,
  upload: 0,
  qdisc: 'cake',
  script: 'piece_of_cake.qos',
  linklayer: 'none',
  overhead: 0,
});

// The header switch saves on its own, so on or off always comes from the router, never from the draft.
const draft = $derived({ ...form, enabled: sqm.data?.enabled ?? form.enabled });
const dirty = $derived(
  sqm.data !== undefined && JSON.stringify(draft) !== JSON.stringify(sqm.data),
);

const formSync = formFrom(sqm, (data) => {
  form = { ...data };
});

const saveMutation = apiMutation({
  fn: ({ next }: { next: SQMSettings; toggle: boolean }) => saveSQM(next),
  toastId: 'sqm',
  progress: () => m.sqm_applying(),
  success: () => m.sqm_saved(),
  invalidate: [getGetSqmQueryKey()],
  // A failed restart can leave the new settings saved: reread what the form is compared with.
  invalidateOnError: true,
  onSuccess: ({ settings }, { toggle }) => {
    // The next switch sends this back with only on or off changed, also when the reread fails.
    queryClient.setQueryData<SQMSettings>([...getGetSqmQueryKey()], settings);
    if (toggle) return; // edits not saved yet stay in the form
    form = { ...settings };
    formSync.refill();
  },
});
const busy = $derived(saveMutation.isPending);

const interfaceOptions = $derived(sqmInterfaceOptions(net.data?.interfaces ?? [], form.interface));

const linklayerLabels: Record<SQMSettings['linklayer'], () => string> = {
  none: m.sqm_linklayer_none,
  ethernet: m.sqm_linklayer_ethernet,
  atm: m.sqm_linklayer_atm,
};

function toggle(enabled: boolean) {
  if (sqm.data) saveMutation.mutate({ next: { ...sqm.data, enabled }, toggle: true });
}

function save(event: SubmitEvent) {
  event.preventDefault();
  saveMutation.mutate({ next: draft, toggle: false });
}

const formId = $props.id();
const luci = luciUrl(window.location, 'admin/network/sqm');
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.sqm_title()} description={m.sqm_page_description()}>
    {#snippet actions()}
      {#if sqm.data}
        <HeaderToggle id="{formId}-enabled" label={m.sqm_title()} hideLabel
          status={sqm.data.enabled ? m.topology_on() : m.topology_off()} kind={sqm.data.enabled ? 'ok' : 'neutral'}
          checked={sqm.data.enabled} disabled={busy} onchange={toggle} />
      {/if}
      <Button variant="ghost" size="sm" href={luci} target="_blank" rel="noopener">
        {m.sqm_open_luci()}<ExternalLink aria-hidden="true" />
      </Button>
    {/snippet}
  </PageHeader>

  <Section title={m.sqm_section_title()} description={m.sqm_section_description()} footerOpen={dirty || busy}>
    <LoadState {...loadView(sqm)}>
      {#if sqm.data}
        <form id={formId} onsubmit={save} class="grid items-start gap-x-12 @4xl/page:grid-cols-2 @max-4xl/page:[&>div+div]:border-t @max-4xl/page:[&>div+div]:pt-3">
          <div class="@container/section @max-4xl/page:pb-3">
          <SettingsRow label={m.sqm_interface()} for="{formId}-interface" description={m.sqm_interface_help()}>
            {#snippet control()}
              <SelectField
                id="{formId}-interface"
                bind:value={form.interface}
                disabled={busy}
                class="w-64"
                options={interfaceOptions}
              />
            {/snippet}
          </SettingsRow>
          <SettingsRow label={m.sqm_download()} for="{formId}-download" description={m.sqm_download_help()}>
            {#snippet control()}
              <Input
                id="{formId}-download"
                type="number"
                min={0}
                max={10000000}
                step={1}
                class="w-28"
                bind:value={form.download}
                required
                disabled={busy}
              />
            {/snippet}
          </SettingsRow>
          <SettingsRow label={m.sqm_upload()} for="{formId}-upload" description={m.sqm_upload_help()}>
            {#snippet control()}
              <Input
                id="{formId}-upload"
                type="number"
                min={0}
                max={10000000}
                step={1}
                class="w-28"
                bind:value={form.upload}
                required
                disabled={busy}
              />
            {/snippet}
          </SettingsRow>
          </div>
          <div class="@container/section">
          <SettingsRow label={m.sqm_qdisc()} for="{formId}-qdisc">
            {#snippet control()}
              <SelectField
                id="{formId}-qdisc"
                bind:value={form.qdisc}
                disabled={busy}
                class="w-64"
                options={SQM_QDISCS.map((v) => ({ value: v, label: v }))}
              />
            {/snippet}
          </SettingsRow>
          <SettingsRow label={m.sqm_script()} for="{formId}-script">
            {#snippet control()}
              <SelectField
                id="{formId}-script"
                bind:value={form.script}
                disabled={busy}
                class="w-64"
                options={SQM_SCRIPTS.map((v) => ({ value: v, label: v }))}
              />
            {/snippet}
          </SettingsRow>
          <SettingsRow label={m.sqm_linklayer()} for="{formId}-linklayer">
            {#snippet control()}
              <SelectField
                id="{formId}-linklayer"
                bind:value={form.linklayer}
                disabled={busy}
                class="w-64"
                options={SQM_LINKLAYERS.map((v) => ({ value: v, label: linklayerLabels[v]() }))}
              />
            {/snippet}
          </SettingsRow>
          <SettingsRow label={m.sqm_overhead()} for="{formId}-overhead" description={m.sqm_overhead_help()}>
            {#snippet control()}
              <Input
                id="{formId}-overhead"
                type="number"
                min={0}
                max={256}
                step={1}
                class="w-28"
                bind:value={form.overhead}
                required
                disabled={busy}
              />
            {/snippet}
          </SettingsRow>
          </div>
        </form>
      {/if}
    </LoadState>
    {#snippet footer()}
      {#if sqm.data}
        <Button variant="default" type="submit" form={formId} disabled={busy}>{m.sqm_save()}</Button>
      {/if}
    {/snippet}
  </Section>
</div>
