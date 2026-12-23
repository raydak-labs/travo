<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import { phraseMatches, RESET_PHRASE, requestFactoryReset } from '../api/factory-reset';
import { m } from '../paraglide/messages.js';
import { apiMutation } from '../query';
import Notice from '../ui/Notice.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

// The typed phrase is the confirmation, so it stays in the dialog that names the consequence.
let open = $state(false);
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

function reset(event: SubmitEvent) {
  event.preventDefault();
  if (busy || !phraseMatches(typed)) return;
  open = false;
  resetMutation.mutate(typed);
}
const formId = $props.id();
</script>

<Section title={m.reset_section()} info={m.reset_info()}>
  {#if started}
    <Notice tone="danger" role="status" aria-live="polite">{m.reset_started()}</Notice>
  {:else}
    <SettingsRow label={m.reset_row()} description={m.reset_intro()}>
      {#snippet control()}
        <Button variant="destructive" size="sm" type="button" disabled={busy} onclick={() => { typed = ''; open = true; }}>{m.reset_open()}</Button>
      {/snippet}
    </SettingsRow>
  {/if}
</Section>

<Dialog.Root bind:open>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.reset_confirm_title()}</Dialog.Title>
      <Dialog.Description>{m.reset_confirm_body()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="grid gap-2" onsubmit={reset}>
      <Label for="{formId}-phrase">{m.reset_type_phrase({ phrase: RESET_PHRASE })}</Label>
      <Input id="{formId}-phrase" bind:value={typed} autocomplete="off" spellcheck={false} />
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { open = false; }}>{m.dialog_cancel()}</Button>
      <Button variant="destructive" type="submit" form={formId} disabled={!phraseMatches(typed)}>{m.reset_action()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
