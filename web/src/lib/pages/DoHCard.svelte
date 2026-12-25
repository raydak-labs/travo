<script lang="ts">
import { slide } from 'svelte/transition';
import Button from '#lib/components/ui/button/button.svelte';
import { FieldError } from '#lib/components/ui/field';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { dohPresets, fetchDoH, saveDoH, validDoH } from '../api/doh';
import { getGetAdGuardDohQueryKey } from '../api/gen';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import { motion } from '../ui/motion';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getGetAdGuardDohQueryKey(), fetchDoH);
let url = $state('');
let failure = $state<string>();

const saveMutation = apiMutation({
  fn: (next: string) => saveDoH(next),
  toastId: 'doh',
  // AdGuard tests the server first (up to its 10 s upstream timeout).
  progress: () => m.doh_testing(),
  success: () => m.doh_saved(),
  invalidate: [getGetAdGuardDohQueryKey()],
  onSuccess: () => {
    url = '';
  },
});
const busy = $derived(saveMutation.isPending);

function save(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  const next = url.trim();
  if (!validDoH(next)) {
    failure = m.doh_err_invalid();
    return;
  }
  failure = undefined;
  saveMutation.mutate(next);
}
</script>

<Section title={m.doh_title()} description={m.doh_short()} info={m.doh_intro()}>
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      {@const ups = loader.data.upstreams ?? []}
      {#if !loader.data.encrypted}<div><Status kind="warn">{m.doh_state_plain()}</Status></div>{/if}
      <SettingsRow label={m.doh_current()} description={ups.join(', ')}>
        {#snippet control()}{#if loader.data?.encrypted}<Status kind="ok">{m.doh_state_encrypted()}</Status>{/if}{/snippet}
      </SettingsRow>
      <form class="flex flex-col gap-3 border-t border-border pt-4" onsubmit={save}>
        <Label class="grid max-w-xl gap-2">
          {m.doh_url()}
          <Input bind:value={url} required maxlength={512} placeholder="https://dns.example/dns-query"
            autocomplete="off" spellcheck={false} disabled={busy} />
        </Label>
        <div class="flex flex-wrap items-center gap-2">
          {#each dohPresets as [name, preset] (preset)}
            <Button variant="outline" size="sm" type="button" class="aria-pressed:bg-muted" aria-pressed={(url.trim() || ups[0]) === preset} disabled={busy} onclick={() => (url = preset)}>{name}</Button>
          {/each}
        </div>
        {#if failure}<FieldError>{failure}</FieldError>{/if}
        {#if busy || (url.trim() !== '' && !(ups.length === 1 && url.trim() === ups[0]))}
          <div class="flex justify-end" transition:slide={motion()}>
            <Button variant="default" type="submit" disabled={busy}>{m.doh_save()}</Button>
          </div>
        {/if}
      </form>
    {/if}
  </LoadState>
</Section>
