<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { phraseMatches, RESET_PHRASE, requestFactoryReset } from '../api/factory-reset';
import { m } from '../paraglide/messages.js';
import { apiMutation } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import Notice from '../ui/Notice.svelte';
import Section from '../ui/Section.svelte';

const confirm = createConfirm();
let typed = $state('');
let started = $state(false);

const resetMutation = apiMutation({
  fn: (phrase: string) => requestFactoryReset(phrase),
  onSuccess: () => {
    typed = '';
    started = true;
  },
});
const busy = $derived(resetMutation.isPending);

async function reset(event: SubmitEvent) {
  event.preventDefault();
  if (busy || !phraseMatches(typed)) return;
  const ok = await confirm.ask({
    title: m.reset_confirm_title(),
    description: m.reset_confirm_body(),
    action: m.reset_action(),
    tone: 'danger',
  });
  if (ok) resetMutation.mutate(typed);
}
</script>

<Section title={m.reset_section()} description={started ? undefined : m.reset_intro()}>
  {#if started}
    <Notice tone="danger" role="status" aria-live="polite">{m.reset_started()}</Notice>
  {:else}
    <form class="flex flex-wrap items-end justify-between gap-3" onsubmit={reset}>
      <Label class="grid w-full max-w-sm gap-1">
        {m.reset_type_phrase({ phrase: RESET_PHRASE })}
        <Input bind:value={typed} autocomplete="off" spellcheck={false} disabled={busy} />
      </Label>
      <Button variant="destructive" type="submit" disabled={busy || !phraseMatches(typed)}>{m.reset_action()}</Button>
    </form>
  {/if}
</Section>

<ConfirmDialog {confirm} />
