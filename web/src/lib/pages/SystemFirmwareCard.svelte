<script lang="ts">
import FileUp from '@lucide/svelte/icons/file-up';
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import {
  applyFirmware,
  boardMatches,
  FIRMWARE_PHRASE,
  fetchFirmware,
  phraseMatches,
  uploadFirmware,
} from '../api/firmware';
import type { FirmwareImage } from '../api/gen';
import { getFirmwareQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const status = apiQuery(() => getFirmwareQueryKey(), fetchFirmware);
const confirm = createConfirm();
let files = $state<FileList>();
let fileInput = $state<HTMLInputElement | null>(null);
let uploaded = $state<FirmwareImage>();
let keepSettings = $state(true);
let typed = $state('');
let started = $state(false);
const image = $derived(uploaded ?? status.data?.staged);
const maxBytes = $derived(status.data?.max_image_bytes ?? 0);
const canKeep = $derived(image?.validation.allow_backup === true);
const keep = $derived(keepSettings && canKeep);

const uploadMutation = apiMutation<File, { image: FirmwareImage }>({
  fn: (file) => uploadFirmware(file),
  onSuccess: (data) => {
    uploaded = data.image;
    typed = '';
  },
  onError: () => {
    // The daemon dropped the previous image before taking this one: show what it holds now.
    uploaded = undefined;
    void invalidate(getFirmwareQueryKey());
  },
});

const flashMutation = apiMutation({
  fn: (vars: { sha256: string; keep: boolean; typed: string }) =>
    applyFirmware(vars.sha256, vars.keep, vars.typed),
  onSuccess: () => {
    started = true;
  },
});

const busy = $derived(uploadMutation.isPending || flashMutation.isPending);

function upload(event: SubmitEvent) {
  event.preventDefault();
  const file = files?.[0];
  if (busy || !file) return;
  // The daemon refuses an image that does not fit before reading it; say so up front.
  if (file.size > maxBytes) {
    notify.error(m.firmware_err_no_room());
    return;
  }
  uploadMutation.mutate(file);
}

async function flash(event: SubmitEvent) {
  event.preventDefault();
  if (busy || !image || !image.validation.valid || !phraseMatches(typed)) return;
  const ok = await confirm.ask({
    title: m.firmware_confirm_title(),
    description: keep ? m.firmware_confirm_keep() : m.firmware_confirm_wipe(),
    action: m.firmware_action(),
    tone: 'danger',
  });
  if (ok) flashMutation.mutate({ sha256: image.sha256, keep, typed });
}
</script>

<Section title={m.firmware_title()}>
  {#if started || status.data?.pending}
    <Notice tone="danger" role="status" aria-live="polite">{m.firmware_started()}</Notice>
  {:else}
    <p class="text-muted-foreground">{m.firmware_intro()}</p>
    <LoadState {...loadView(status)}>
      <form class="flex flex-col gap-3" onsubmit={upload}>
        <!-- The native picker shows the browser's language; the button and file name are ours. -->
        <SettingsRow label={m.firmware_image()} description={m.firmware_file({ max: formatBytes(maxBytes) })} for="firmware-file">
          {#snippet control()}
            <input id="firmware-file" type="file" accept=".bin,.img,.itb" class="sr-only" bind:this={fileInput} bind:files disabled={busy} />
            <span class="text-sm break-all text-muted-foreground">{files?.[0] ? `${files[0].name} · ${formatBytes(files[0].size)}` : m.firmware_no_file()}</span>
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => fileInput?.click()}><FileUp aria-hidden="true" />{m.firmware_choose()}</Button>
          {/snippet}
        </SettingsRow>
        <div class="flex justify-end">
          <Button variant={files?.length ? 'default' : 'outline'} type="submit" disabled={busy || !files?.length}>
            {busy && !image ? m.firmware_uploading() : m.firmware_upload()}
          </Button>
        </div>
      </form>
      {#if image}
        <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
          <dt class="text-muted-foreground">{m.firmware_validation()}</dt>
          <dd>
            <Status kind={image.validation.valid ? 'ok' : 'danger'}>
              {image.validation.valid ? m.firmware_valid() : m.firmware_invalid()}
            </Status>
          </dd>
          <dt class="text-muted-foreground">{m.firmware_board()}</dt>
          <dd>
            <Status kind={boardMatches(image) ? 'ok' : 'danger'}>
              {boardMatches(image) ? m.firmware_board_match({ board: image.board }) : m.firmware_board_mismatch({ board: image.board })}
            </Status>
          </dd>
          <dt class="text-muted-foreground">{m.firmware_size()}</dt>
          <dd>{formatBytes(image.size)}</dd>
          <dt class="text-muted-foreground">{m.firmware_sha()}</dt>
          <dd class="break-all font-mono text-sm">{image.sha256}</dd>
        </dl>
        <Notice tone="warn" role="note">
          {#if !image.packages_known}
            {m.firmware_packages_unknown()}
          {:else if image.dropped_packages.length === 0}
            {m.firmware_packages_none()}
          {:else}
            {m.firmware_packages_dropped({ count: image.dropped_packages.length })}
            <ul class="mt-1 text-sm">
              {#each image.dropped_packages as name (name)}<li class="break-all">{name}</li>{/each}
            </ul>
          {/if}
        </Notice>
        {#if image.validation.valid}
          <form class="flex flex-col gap-3" onsubmit={flash}>
            <label class="flex items-center gap-2">
              <input
                type="checkbox"
                checked={keep}
                onchange={(e) => (keepSettings = e.currentTarget.checked)}
                disabled={busy || !canKeep}
              />
              {m.firmware_keep()}
            </label>
            {#if !canKeep}<Status kind="warn">{m.firmware_no_backup()}</Status>{/if}
            {#if !keep}<Status kind="danger">{m.firmware_wipe_warning()}</Status>{/if}
            <Label class="grid gap-1">
              {m.firmware_type_phrase({ phrase: FIRMWARE_PHRASE })}
              <Input bind:value={typed} autocomplete="off" spellcheck={false} disabled={busy} />
            </Label>
            <div>
              <Button variant="destructive" type="submit" disabled={busy || !phraseMatches(typed)}>{m.firmware_action()}</Button>
            </div>
          </form>
        {:else}
          <p class="text-muted-foreground">{m.firmware_invalid_hint()}</p>
        {/if}
      {/if}
    </LoadState>
  {/if}
</Section>

<ConfirmDialog {confirm} />
