<script lang="ts">
import CalendarClock from '@lucide/svelte/icons/calendar-clock';
import Plus from '@lucide/svelte/icons/plus';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Button from '#lib/components/ui/button/button.svelte';
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import { getGetWiFiScheduleQueryKey } from '../api/gen';
import {
  dayName,
  daysLabel,
  emptyForm,
  fetchSchedule,
  formFrom,
  formProblem,
  lastRun,
  outcomeLabel,
  type RuleForm,
  removeRule,
  runTime,
  saveWithConsent,
  setRuleEnabled,
  upsertRule,
  type WiFiScheduleRule,
  weekOrder,
} from '../api/wifi-schedule';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

const schedule = apiQuery(() => getGetWiFiScheduleQueryKey(), fetchSchedule);
const confirm = createConfirm();
let saving = $state(false);
let open = $state(false);
let form = $state<RuleForm>(emptyForm([]));
const problem = $derived(formProblem(form));

function apName(section: string): string {
  return schedule.data?.aps.find((ap) => ap.section === section)?.ssid || section;
}

// Saves the set `next` builds; the lockout dialog decides the acknowledgement.
async function save(
  next: (acknowledge: boolean) => WiFiScheduleRule[],
  done: string,
  ssid: string,
) {
  if (saving) return false;
  saving = true;
  try {
    const result = await saveWithConsent(next, () =>
      confirm.ask({
        title: m.wifi_schedule_lockout_title(),
        description: m.wifi_schedule_lockout_body({ ssid }),
        action: m.wifi_schedule_save_anyway(),
        tone: 'danger',
      }),
    );
    if ('cancelled' in result) return false;
    if ('error' in result) {
      notify.error(result.error);
      return false;
    }
    notify.success(done);
    void invalidate(getGetWiFiScheduleQueryKey());
    return true;
  } finally {
    saving = false;
  }
}

function add() {
  form = emptyForm(schedule.data?.aps ?? []);
  open = true;
}

function edit(rule: WiFiScheduleRule) {
  form = formFrom(rule);
  open = true;
}

async function submit(event: SubmitEvent) {
  event.preventDefault();
  const rules = schedule.data?.rules;
  if (!rules || problem) return;
  const snapshot = { ...form, days: [...form.days] };
  if (
    await save(
      (ack) => upsertRule(rules, snapshot, ack),
      m.wifi_schedule_saved(),
      apName(snapshot.section),
    )
  )
    open = false;
}

function toggleDay(day: number, on: boolean) {
  form.days = on ? [...form.days, day] : form.days.filter((d) => d !== day);
}

function pause(rule: WiFiScheduleRule) {
  const rules = schedule.data?.rules ?? [];
  const enabled = !rule.enabled;
  void save(
    (ack) => setRuleEnabled(rules, rule.id, enabled, ack),
    enabled ? m.wifi_schedule_resumed() : m.wifi_schedule_paused(),
    apName(rule.section),
  );
}

async function remove(rule: WiFiScheduleRule) {
  const ok = await confirm.ask({
    title: m.wifi_schedule_delete_title(),
    description: m.wifi_schedule_delete_body({ ssid: apName(rule.section) }),
    action: m.wifi_schedule_delete(),
    tone: 'danger',
  });
  if (!ok) return;
  const rules = schedule.data?.rules ?? [];
  void save(() => removeRule(rules, rule.id), m.wifi_schedule_deleted(), apName(rule.section));
}
</script>

<Section title={m.wifi_schedule_title()}
  description={schedule.data?.zone ? m.wifi_schedule_zone({ zone: schedule.data.zone }) : m.wifi_schedule_local()}>
{#snippet actions()}
  {#if schedule.data}
    <Button variant="outline" size="sm" type="button"
      disabled={saving || schedule.data.aps.length === 0 || schedule.data.rules.length >= 16} onclick={add}>
      <Plus aria-hidden="true" />{m.wifi_schedule_add()}
    </Button>
  {/if}
{/snippet}
<LoadState {...loadView(schedule)}>
  {#if schedule.data}
    {@const view = schedule.data}
    {#if view.cronRunning === false && view.rules.length > 0}
      <Notice tone="warn" role="status">{m.wifi_schedule_cron_stopped()}</Notice>
    {/if}
    {#if view.rules.length === 0}
      <EmptyState icon={CalendarClock} title={m.wifi_schedule_empty()} text={view.cronRunning === false ? m.wifi_schedule_cron_stopped() : m.wifi_schedule_empty_text()} />
    {:else}
      <div role="group" aria-label={m.wifi_schedule_title()}>
        {#each view.rules as rule (rule.id)}
          {@const run = lastRun(view.runs, rule.id)}
          <SettingsRow
            label={apName(rule.section)}
            description={[m.wifi_schedule_window({ off: rule.off, on: rule.on, days: daysLabel(rule.days) }), run ? m.wifi_schedule_last({ time: runTime(run.at, view.zone), action: run.action, outcome: outcomeLabel(run.outcome) }) : ''].filter(Boolean).join(' · ')}
          >
            {#snippet control()}
              <Button variant="outline" size="sm" type="button" disabled={saving}
                aria-label={m.wifi_schedule_edit_name({ ssid: apName(rule.section) })}
                onclick={() => edit(rule)}>{m.wifi_ap_edit()}</Button>
              <Switch aria-label={rule.enabled ? m.wifi_schedule_pause() : m.wifi_schedule_resume()} disabled={saving}
                bind:checked={() => rule.enabled, () => pause(rule)} />
              <Button variant="ghost" size="icon" type="button" disabled={saving}
                aria-label={m.wifi_schedule_delete_name({ ssid: apName(rule.section) })}
                onclick={() => remove(rule)}><Trash2 aria-hidden="true" size={16} /></Button>
            {/snippet}
          </SettingsRow>
        {/each}
      </div>
    {/if}
  {/if}
</LoadState>
</Section>

<Dialog.Root bind:open>
<Dialog.Content portalProps={{ disabled: typeof window === "undefined" }} showCloseButton={false}
 aria-label={m.wifi_schedule_dialog()} class="w-[min(90vw,26rem)] rounded-lg border border-border bg-surface p-5 text-fg">
  <form class="space-y-4" onsubmit={submit}>
    <Dialog.Title level={2} class="text-lg font-semibold">{m.wifi_schedule_dialog()}</Dialog.Title>
    <Label class="grid gap-1">
      {m.wifi_schedule_ap()}
      <SelectField bind:value={form.section} disabled={saving} class="w-full"
        options={(schedule.data?.aps ?? []).map((ap) => ({ value: ap.section, label: `${ap.ssid || ap.section}${ap.guest ? ` (${m.wifi_ap_guest()})` : ''}` }))} />
    </Label>
    <div class="flex gap-3">
      <Label class="grid flex-1 gap-1">
        {m.wifi_schedule_off()}
        <Input type="time" bind:value={form.off} required disabled={saving} />
      </Label>
      <Label class="grid flex-1 gap-1">
        {m.wifi_schedule_on()}
        <Input type="time" bind:value={form.on} required disabled={saving} />
      </Label>
    </div>
    <fieldset class="grid gap-1">
      <legend class="text-sm font-medium">{m.wifi_schedule_days()}</legend>
      <div class="flex flex-wrap gap-3">
        {#each weekOrder as day (day)}
          <label class="flex items-center gap-1 text-sm">
            <Checkbox checked={form.days.includes(day)} disabled={saving}
              onCheckedChange={(on) => toggleDay(day, on === true)} />
            {dayName(day)}
          </label>
        {/each}
      </div>
    </fieldset>
    <p class="text-sm text-muted-foreground">{m.wifi_schedule_hint()}</p>
    {#if problem}
      <p class="text-sm text-danger" role="alert">{problem}</p>
    {/if}
    <div class="flex justify-end gap-2">
      <Button variant="outline" type="button" onclick={() => (open = false)}>{m.wifi_join_cancel()}</Button>
      <Button type="submit" disabled={saving || problem !== undefined}>{m.wifi_ap_save()}</Button>
    </div>
  </form>
</Dialog.Content>
</Dialog.Root>

<ConfirmDialog {confirm} />
