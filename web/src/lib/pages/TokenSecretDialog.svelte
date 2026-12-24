<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Label from '#lib/components/ui/label/label.svelte';
import type { ApiTokenCreated } from '../api/gen';
import { copyField } from '../clipboard';
import { m } from '../paraglide/messages.js';
import Notice from '../ui/Notice.svelte';
import SecretInput from '../ui/SecretInput.svelte';

// Shows a freshly created token's secret exactly once. Closing drops it from memory.
let { created, close }: { created: ApiTokenCreated | undefined; close: () => void } = $props();

const fieldId = $props.id();
let field: HTMLInputElement | null = $state(null);
let copied = $state<boolean>();

async function copy() {
  copied = await copyField(field);
}

function onOpenChange(open: boolean) {
  if (open) return;
  copied = undefined;
  close();
}
</script>

<Dialog.Root open={created !== undefined} {onOpenChange}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }} showCloseButton={false}
    class="w-[min(90vw,30rem)] rounded-lg border border-border bg-surface p-5 text-fg">
    <Dialog.Title level={2} class="text-lg font-semibold">{m.tokens_secret_title()}</Dialog.Title>
    <Dialog.Description>{m.tokens_secret_once()}</Dialog.Description>
    {#if created}
      <div class="grid gap-2">
<Label for={fieldId}>{m.tokens_secret_label({ name: created.name })}</Label>
<SecretInput id={fieldId} bind:ref={field} value={created.token} readonly inputClass="font-mono text-sm" autocomplete="off" onfocus={() => field?.select()} />
</div>
    {/if}
    {#if copied === false}
      <Notice tone="danger">{m.tokens_copy_failed()}</Notice>
    {/if}
    <div class="flex justify-end gap-2">
      <Button variant="outline" type="button" onclick={copy}>
        {copied ? m.tokens_copied() : m.tokens_copy()}
      </Button>
      <Button variant="default" type="button" onclick={() => onOpenChange(false)}>{m.tokens_done()}</Button>
    </div>
  </Dialog.Content>
</Dialog.Root>
