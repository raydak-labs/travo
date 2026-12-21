<script lang="ts">
import ToggleLeft from '@lucide/svelte/icons/toggle-left';
import {
  actionLabel,
  type ButtonAction,
  buttonActions,
  confirmText,
  fetchButtons,
  positionLabel,
  runLabel,
  saveButtonAction,
} from '../api/buttons';
import { getButtonsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { runTime } from '../api/wifi-schedule';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getButtonsQueryKey(), fetchButtons);
const confirm = createConfirm();
const saveMutation = apiMutation({
  fn: ({ name, action }: { name: string; action: ButtonAction }) => saveButtonAction(name, action),
  success: () => m.buttons_saved(),
  invalidate: [getButtonsQueryKey()],
});
const busy = $derived(saveMutation.isPending);

async function save(name: string, action: ButtonAction) {
  if (busy) return;
  const description = confirmText(action);
  if (description) {
    const ok = await confirm.ask({
      title: m.buttons_confirm_title(),
      description,
      action: m.buttons_confirm_action(),
      tone: 'danger',
    });
    if (!ok) return;
  }
  saveMutation.mutate({ name, action });
}
// Device-tree labels are lowercase kernel names (`reset`, `switch`); show them as words.
const buttonName = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);
const sectionId = $props.id();
</script>

<Section title={m.buttons_title()}>
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      {#if loader.data.buttons.length === 0}
        <EmptyState icon={ToggleLeft} title={m.buttons_none()} />
      {:else}
        <div role="group" aria-label={m.buttons_title()}>
          {#each loader.data.buttons as button (button.name)}
            {@const last = button.last ? m.buttons_last({ time: runTime(button.last.at, undefined), position: positionLabel(button.last.position), outcome: runLabel(button.last) }) : ''}
            {@const controlId = `${sectionId}-${button.name}`}
            <SettingsRow
              label={buttonName(button.label || button.name)}
              for={button.configurable ? controlId : undefined}
              description={button.configurable ? m.buttons_switch_hint() : m.buttons_stock_hint()}
            >
              {#snippet below()}
                {#if last}<p class="text-sm text-muted-foreground">{last}</p>{/if}
              {/snippet}
              {#snippet control()}
                {#if button.configurable}
                  <SelectField id={controlId} value={button.action} disabled={busy} class="w-48"
                    onchange={(v) => void save(button.name, v as ButtonAction)}
                    options={buttonActions.map((a) => ({ value: a, label: actionLabel(a) }))} />
                {:else}
                  <Status kind="neutral">{m.buttons_stock()}</Status>
                {/if}
              {/snippet}
            </SettingsRow>
          {/each}
        </div>
      {/if}
    {/if}
  </LoadState>
</Section>
<ConfirmDialog {confirm} />
