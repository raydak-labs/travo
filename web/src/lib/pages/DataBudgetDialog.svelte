<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import type { DataUsageBudget } from '../api/data-usage';
import { bytesToGib, gibToBytes } from '../data-usage';
import { m } from '../paraglide/messages.js';
import { uplinkLabel } from '../topology-labels';
import SettingsRow from '../ui/SettingsRow.svelte';

// Mounted per opening, so the form starts from the saved budget every time.
let {
  budget,
  busy,
  save,
  close,
}: {
  budget: DataUsageBudget;
  busy: boolean;
  save: (budget: DataUsageBudget) => void;
  close: () => void;
} = $props();

const ALL_UPLINKS = ['wan', 'wwan', 'usbtether'] as const;
const formId = $props.id();

function initial(b: DataUsageBudget) {
  return {
    enabled: b.enabled,
    gib: b.limit_bytes > 0 ? bytesToGib(b.limit_bytes) : 10,
    warn: b.warn_percent,
    startDay: b.start_day,
    uplinks: [...b.uplinks] as string[],
  };
}
// svelte-ignore state_referenced_locally
let form = $state(initial(budget));

function submit(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  save({
    enabled: form.enabled,
    limit_bytes: form.enabled ? gibToBytes(form.gib) : 0,
    warn_percent: form.warn,
    start_day: form.startDay,
    uplinks: ALL_UPLINKS.filter((u) => form.uplinks.includes(u)),
  });
}
</script>

<Dialog.Root open onOpenChange={(open) => { if (!open) close(); }}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.usage_budget()}</Dialog.Title>
      <Dialog.Description>{m.usage_budget_note()} {m.usage_budget_info()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} onsubmit={submit}>
      <SettingsRow label={m.usage_budget_enabled()} for="{formId}-on">
        {#snippet control()}<Switch id="{formId}-on" bind:checked={form.enabled} disabled={busy} />{/snippet}
      </SettingsRow>
      <SettingsRow label={m.usage_limit_gib()} for="{formId}-gib">
        {#snippet control()}<Input id="{formId}-gib" class="w-28" type="number" min={0.01} step={0.01} bind:value={form.gib} required={form.enabled} disabled={busy || !form.enabled} />{/snippet}
      </SettingsRow>
      <SettingsRow label={m.usage_warn_percent()} for="{formId}-warn">
        {#snippet control()}<Input id="{formId}-warn" class="w-28" type="number" min={1} max={100} bind:value={form.warn} required disabled={busy} />{/snippet}
      </SettingsRow>
      <SettingsRow label={m.usage_start_day()} for="{formId}-day">
        {#snippet control()}<Input id="{formId}-day" class="w-28" type="number" min={1} max={28} bind:value={form.startDay} required disabled={busy} />{/snippet}
      </SettingsRow>
      <SettingsRow label={m.usage_counted()}>
        {#snippet control()}
          {#each ALL_UPLINKS as u (u)}
            <Label class="font-normal">
              <Checkbox bind:checked={() => form.uplinks.includes(u), (on) => { form.uplinks = on ? [...form.uplinks, u] : form.uplinks.filter((x) => x !== u); }} disabled={busy} />{uplinkLabel(u)}
            </Label>
          {/each}
        {/snippet}
      </SettingsRow>
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={close}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={busy || form.uplinks.length === 0}>{m.usage_save()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
