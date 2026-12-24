<script lang="ts">
import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
import FileUp from '@lucide/svelte/icons/file-up';
import KeyRound from '@lucide/svelte/icons/key-round';
import Plus from '@lucide/svelte/icons/plus';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import * as DropdownMenu from '#lib/components/ui/dropdown-menu';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import * as Table from '#lib/components/ui/table';
import Textarea from '#lib/components/ui/textarea/textarea.svelte';
import { errorCode } from '../api/request';
import '../api/client';
import {
  deleteVpnProfile,
  getGetVpnProfilesQueryKey,
  getGetVpnStatusQueryKey,
  postVpnProfile,
  selectVpnProfile,
} from '../api/gen';
import { fetchVpnProfiles, fetchVpnStatus } from '../api/vpn-status';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import {
  createTunnelControl,
  tunnelEnabled,
  tunnelProfile,
  tunnelStates,
} from '../vpn-tunnel.svelte';
import VPNTunnelSwitch from './VPNTunnelSwitch.svelte';
import WireGuardConnection from './WireGuardConnection.svelte';

// WireGuard: the tunnel switch and the profile list. Adding a profile is a dialog (paste or
// file). Using another profile while the tunnel is on restarts the tunnel with it.
const request = new AbortController();
const status = apiQuery(() => getGetVpnStatusQueryKey(), fetchVpnStatus, 10000);
const profiles = apiQuery(
  () => getGetVpnProfilesQueryKey(),
  fetchVpnProfiles,
  // As often as the status: another device may select or import one meanwhile.
  10000,
);
const tunnel = createTunnelControl(() => invalidate(getGetVpnStatusQueryKey()));
const confirm = createConfirm();
const formId = $props.id();
// Old state says nothing sure about on or off, and that decides what Use and Delete do.
const unsure = $derived(!status.data || status.isError || status.data.stale);
const enabled = $derived(status.data !== undefined && tunnelEnabled(status.data.state));
const running = $derived(
  enabled && status.data ? tunnelProfile(status.data, profiles.data) : undefined,
);
const selected = $derived(profiles.data?.profiles.find((p) => p.id === profiles.data?.selected_id));
// Why the switch is off-limits.
const tunnelHint = $derived(
  status.data && !enabled && !selected ? m.vpn_tunnel_needs_profile() : undefined,
);
// A refused or rolled-back switch leaves the tunnel on the old profile. Not while one is being
// applied: the status then already reads the staged one.
const outdated = $derived(
  enabled &&
    !tunnel.busy &&
    !unsure &&
    status.data?.profile_id != null &&
    selected !== undefined &&
    selected.id !== status.data.profile_id,
);
// Applied before the running profile was recorded: using the selected one again records it.
const unrecorded = $derived(enabled && status.data?.profile_id == null);
// While the change waits for an answer the router already runs it: know that before it is kept.
$effect(() => {
  if (tunnel.transaction?.state === 'pending') void invalidate(getGetVpnStatusQueryKey());
});
let adding = $state(false);
let name = $state('');
let config = $state('');
let pending = $state(false);
onDestroy(() => {
  tunnel.stop();
  request.abort();
  config = '';
});

function openAdd() {
  name = '';
  config = '';
  adding = true;
}

async function readFile(event: Event & { currentTarget: HTMLInputElement }) {
  const file = event.currentTarget.files?.[0];
  if (!file) return;
  config = await file.text();
  if (!name.trim()) name = file.name.replace(/\.conf$/i, '');
}

async function remove(profile: { id: string; name: string }) {
  const ok = await confirm.ask({
    title: m.vpn_delete_title({ name: profile.name }),
    description:
      enabled && status.data?.profile_id === profile.id
        ? m.vpn_delete_running_body()
        : m.vpn_delete_body(),
    action: m.vpn_delete(),
    tone: 'danger',
  });
  if (ok) void change('delete', profile.id, profile.name);
}

/** Off: only remember it. On: restart the tunnel with it, guarded like the tunnel switch. */
async function use(profile: { id: string; name: string }) {
  if (!enabled) return void change('select', profile.id, profile.name);
  const ok = await confirm.ask({
    title: m.vpn_switch_title({ name: profile.name }),
    description: m.vpn_switch_body(),
    action: m.vpn_switch(),
  });
  if (!ok || tunnel.busy) return;
  // Always select: the router applies its own selection, which another device may have changed.
  if (await change('select', profile.id, profile.name)) void tunnel.run(true);
}

async function keep(profile: { id: string; name: string }) {
  if (await change('select', profile.id, profile.name)) {
    notify.success(m.vpn_kept({ name: profile.name }));
  }
}

const failed = {
  import: m.vpn_import_failed,
  select: m.vpn_select_failed,
  delete: m.vpn_delete_failed,
};
const reasons: Record<string, () => string> = {
  invalid_profile: m.vpn_invalid,
  profile_limit: m.vpn_limit,
  profile_not_found: m.vpn_profile_gone,
  transaction_pending: m.vpn_tunnel_busy,
  uci_busy: m.vpn_tunnel_busy,
  vpn_tunnel_unavailable: m.vpn_keys_not_removed,
};

/** Resolves to whether the change was saved. */
async function change(
  action: 'import' | 'select' | 'delete',
  id = '',
  label = name,
): Promise<boolean> {
  if (pending) return false;
  pending = true;
  try {
    const options = { signal: request.signal };
    const response =
      action === 'import'
        ? await postVpnProfile({ name, config }, options)
        : action === 'select'
          ? await selectVpnProfile(id, options)
          : await deleteVpnProfile(id, options);
    if (request.signal.aborted) return false;
    if (!response.data) {
      const code = errorCode(response.error) ?? '';
      notify.error(
        failed[action]({ name: label }),
        undefined,
        (reasons[code] ?? m.vpn_save_failed)(),
      );
      if (code === 'profile_not_found') void invalidate(getGetVpnProfilesQueryKey());
      return false;
    }
    if (action === 'import') {
      adding = false;
      name = '';
      config = '';
    }
    // With the tunnel on, the tunnel change that follows a selection reports the result.
    if (action === 'import') notify.success(m.vpn_imported({ name: label }));
    else if (action === 'delete') notify.success(m.vpn_profile_deleted({ name: label }));
    else if (!enabled) notify.success(m.vpn_profile_selected({ name: label }));
    // The tunnel's state names the selection ("Profile ready"), so it moves with it.
    await invalidate(getGetVpnProfilesQueryKey(), getGetVpnStatusQueryKey());
    return true;
  } catch {
    if (!request.signal.aborted)
      notify.error(failed[action]({ name: label }), undefined, m.vpn_save_failed());
    return false;
  } finally {
    if (!request.signal.aborted) pending = false;
  }
}
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_vpn_wireguard()} description={m.wireguard_page_description()}>
    {#snippet actions()}
      {#if status.data}
        {@const snapshot = status.data}
        {@const badge = tunnelStates[snapshot.state]}
        <VPNTunnelSwitch id="wireguard-tunnel-switch" {snapshot} control={tunnel} canEnable={selected !== undefined}
          header={{ label: m.vpn_tunnel(), status: badge.label(), kind: badge.kind, title: tunnelHint }} />
      {/if}
    {/snippet}
  </PageHeader>
  {#if !status.isSuccess && !status.data}
    <LoadState {...loadView(status)}><span></span></LoadState>
  {/if}

  {#if status.data && enabled}
    {#if outdated && selected}
      {@const next = selected}
      <Notice tone="warn" title={running ? m.vpn_still_using({ name: running.name }) : m.vpn_still_using_deleted()}>
        {m.vpn_still_using_body({ name: next.name })}
        {#snippet actions()}
          <Button size="sm" type="button" disabled={pending} onclick={() => use(next)}>{m.vpn_switch_to({ name: next.name })}</Button>
          {#if running}
            {@const old = running}
            <Button variant="outline" size="sm" class="bg-background dark:bg-background" type="button" disabled={pending} onclick={() => keep(old)}>{m.vpn_keep({ name: old.name })}</Button>
          {/if}
        {/snippet}
      </Notice>
    {/if}
    <WireGuardConnection snapshot={status.data} profiles={profiles.data} stale={status.isError || status.data.stale} />
  {/if}

  <Section title={m.vpn_saved_profiles()} description={tunnelHint}>
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" disabled={pending} onclick={openAdd}><Plus aria-hidden="true" />{m.vpn_add_profile()}</Button>
    {/snippet}
    <LoadState {...loadView(profiles)}>
      {#if profiles.data}
        {#if profiles.data.profiles.length === 0}
          <EmptyState icon={KeyRound} title={m.vpn_no_profiles()} text={m.vpn_no_profiles_text()} />
        {:else}
          <Table.Root>
            <Table.Header>
              <Table.Row>
                <Table.Head>{m.vpn_name()}</Table.Head>
                <Table.Head class="w-28"><span class="sr-only">{m.table_actions()}</span></Table.Head>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {#each profiles.data.profiles as profile (profile.id)}
                <Table.Row>
                  <Table.Cell class="whitespace-normal">
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span class="font-medium break-all">{profile.name}</span>
                      {#if profile.id === running?.id}<Status kind="ok">{m.vpn_in_use()}</Status>
                      {:else if profile.id === selected?.id}<Status kind="neutral">{m.vpn_selected()}</Status>{/if}
                    </div>
                  </Table.Cell>
                  <Table.Cell class="text-right whitespace-nowrap">
                    <div class="flex items-center justify-end gap-1">
                    {#if profile.id !== running?.id && (profile.id !== selected?.id || unrecorded)}
                      <Button variant="outline" size="sm" type="button" disabled={pending || tunnel.busy || unsure}
                        aria-label={enabled ? m.vpn_switch_to({ name: profile.name }) : m.vpn_select_name({ name: profile.name })}
                        onclick={() => use(profile)}>{enabled ? m.vpn_switch() : m.vpn_select()}</Button>
                    {/if}
                    <DropdownMenu.Root>
                      <DropdownMenu.Trigger>
                        {#snippet child({ props })}
                          <Button {...props} variant="ghost" size="icon" aria-label={m.table_row_menu({ name: profile.name })} disabled={pending || unsure}>
                            <EllipsisVertical aria-hidden="true" size={16} />
                          </Button>
                        {/snippet}
                      </DropdownMenu.Trigger>
                      <DropdownMenu.Content align="end">
                        <DropdownMenu.Item variant="destructive" onSelect={() => remove(profile)}>{m.vpn_delete()}</DropdownMenu.Item>
                      </DropdownMenu.Content>
                    </DropdownMenu.Root>
                    </div>
                  </Table.Cell>
                </Table.Row>
              {/each}
            </Table.Body>
          </Table.Root>
        {/if}
      {/if}
    </LoadState>
  </Section>
</div>

<Dialog.Root bind:open={adding} onOpenChange={(open) => { if (!open) config = ''; }}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.vpn_add_profile()}</Dialog.Title>
      <Dialog.Description>{m.vpn_import_description()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="grid gap-4" autocomplete="off" onsubmit={(event) => { event.preventDefault(); void change('import'); }}>
      <div class="grid gap-2">
        <Label for="{formId}-name">{m.vpn_name()}</Label>
        <Input id="{formId}-name" bind:value={name} required disabled={pending} />
      </div>
      <div class="grid gap-2">
        <Label for="{formId}-config">{m.vpn_config()}</Label>
        <Textarea id="{formId}-config" class="w-full font-mono text-xs" rows={8} bind:value={config} required disabled={pending} spellcheck="false" placeholder="[Interface]"></Textarea>
      </div>
      <div>
        <input id="{formId}-file" type="file" accept=".conf,text/plain" class="sr-only" disabled={pending} onchange={readFile} />
        <Button variant="outline" size="sm" type="button" disabled={pending}
          onclick={() => document.getElementById(`${formId}-file`)?.click()}><FileUp aria-hidden="true" />{m.vpn_config_file()}</Button>
      </div>
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { adding = false; }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={pending || !name.trim() || !config.trim()}>{m.vpn_add_profile()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<ConfirmDialog {confirm} />
