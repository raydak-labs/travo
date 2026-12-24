<script lang="ts">
import Lightbulb from '@lucide/svelte/icons/lightbulb';
import Button from '#lib/components/ui/button/button.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import type { LEDSchedule } from '../api/gen';
import { getGetLedsQueryKey } from '../api/gen';
import {
  fetchLEDs,
  ledLabel,
  saveLEDSchedule,
  scheduleProblem,
  setLEDOff,
  setLEDsOff,
} from '../api/leds';
import { formFrom } from '../form.svelte';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

const loader = apiQuery(() => getGetLedsQueryKey(), fetchLEDs);
let form = $state<LEDSchedule>({ enabled: false, off_at: '23:00', on_at: '07:00' });
const formSync = formFrom(loader, (data) => {
  form = { ...data.schedule };
});
const dirty = $derived.by(() => {
  const s = loader.data?.schedule;
  return (
    s !== undefined &&
    (form.enabled !== s.enabled || form.off_at !== s.off_at || form.on_at !== s.on_at)
  );
});
const problem = $derived(scheduleProblem(form));

const mutation = apiMutation({
  fn: ({
    action,
  }: {
    action: () => ReturnType<typeof setLEDsOff>;
    done: string;
    refill?: boolean;
  }) => action(),
  success: (_data, { done }) => done,
  invalidate: [getGetLedsQueryKey()],
  onSuccess: (_data, { refill }) => {
    if (refill) formSync.refill();
  },
});
const busy = $derived(mutation.isPending);

function toggle(off: boolean) {
  mutation.mutate({
    action: () => setLEDsOff(off),
    done: off ? m.leds_turned_off() : m.leds_turned_default(),
  });
}

function save(event: SubmitEvent) {
  event.preventDefault();
  if (problem) return;
  const snapshot = { ...form };
  mutation.mutate({
    action: () => saveLEDSchedule(snapshot),
    done: m.leds_schedule_saved(),
    refill: true,
  });
}
const formId = $props.id();
</script>

<Section title={m.leds_title()} description={loader.data?.leds.length ? (loader.data.off ? m.leds_held_off() : m.leds_all_hint()) : undefined}>
  {#snippet actions()}
    {#if loader.data?.leds.length}
      {@const view = loader.data}
      <Switch id="leds-all" aria-label={m.leds_all()} bind:checked={() => !view.off, (on) => toggle(!on)} disabled={busy} />
    {/if}
  {/snippet}
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      {@const view = loader.data}
      {#if view.leds.length === 0}
        <EmptyState icon={Lightbulb} title={m.leds_none()} />
      {:else}
        <div aria-label={m.leds_title()} role="group">
          {#each view.leds as led (led.name)}
            <SettingsRow label={ledLabel(led.name)} for="led-{led.name}">
              {#snippet control()}
                <Switch id="led-{led.name}" disabled={busy}
                  bind:checked={() => !led.held_off, (on) => mutation.mutate({ action: () => setLEDOff(led.name, !on), done: on ? m.leds_one_default({ name: ledLabel(led.name) }) : m.leds_one_off({ name: ledLabel(led.name) }) })} />
              {/snippet}
            </SettingsRow>
          {/each}
        </div>
      {/if}

    {/if}
  </LoadState>
</Section>

<Section title={m.leds_schedule()} footerOpen={dirty}>
  {#if loader.data}
    <form id={formId} onsubmit={save}>
      <SettingsRow label={m.leds_schedule_row()} description={m.leds_schedule_hint()} for="leds-night">
        {#snippet control()}
          <Switch id="leds-night" bind:checked={form.enabled} disabled={busy} />
        {/snippet}
      </SettingsRow>
      {#if form.enabled}
      <SettingsRow label={m.leds_schedule_window()} for="leds-off-at">
        {#snippet control()}
          <Input id="leds-off-at" type="time" class="w-28" aria-label={m.leds_schedule_off()} bind:value={form.off_at} required disabled={busy} />
          <span class="text-muted-foreground">–</span>
          <Input type="time" class="w-28" aria-label={m.leds_schedule_on()} bind:value={form.on_at} required disabled={busy} />
        {/snippet}
      </SettingsRow>
      {#if problem}<Status kind="warn">{problem}</Status>{/if}
      {/if}
    </form>
  {/if}
  {#snippet footer()}
    {#if loader.data}
      <Button variant="default" type="submit" form={formId} disabled={busy || problem !== undefined}>{m.leds_schedule_save()}</Button>
    {/if}
  {/snippet}
</Section>
