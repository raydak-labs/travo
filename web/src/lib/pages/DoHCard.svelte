<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { dohPresets, fetchDoH, saveDoH, validDoH } from '../api/doh';
import { getAdGuardDohQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getAdGuardDohQueryKey(), fetchDoH);
let url = $state('');
let failure = $state<string>();

const saveMutation = apiMutation({
  fn: (next: string) => saveDoH(next),
  toastId: 'doh',
  // AdGuard tests the server first (up to its 10 s upstream timeout).
  progress: () => m.doh_testing(),
  success: () => m.doh_saved(),
  invalidate: [getAdGuardDohQueryKey()],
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
      <div class="flex flex-wrap items-center gap-2">
        <Status kind={loader.data.encrypted ? 'ok' : 'warn'}>
          {loader.data.encrypted ? m.doh_state_encrypted() : m.doh_state_plain()}
        </Status>
        <span class="break-all text-sm text-muted-foreground">{ups.join(', ')}</span>
      </div>
      <form class="flex flex-col gap-3" onsubmit={save}>
        <div class="flex flex-wrap gap-2">
          {#each dohPresets as [name, preset] (preset)}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => (url = preset)}>{name}</Button>
          {/each}
        </div>
        <Label class="grid max-w-xl gap-1">
          {m.doh_url()}
          <Input bind:value={url} required maxlength={512} placeholder="https://dns10.quad9.net/dns-query"
            autocomplete="off" spellcheck={false} disabled={busy} />
        </Label>
        {#if failure}<p class="text-sm text-danger" role="alert">{failure}</p>{/if}
        <div>
          <Button variant="default" type="submit" disabled={busy}>{m.doh_save()}</Button>
        </div>
      </form>
    {/if}
  </LoadState>
</Section>
