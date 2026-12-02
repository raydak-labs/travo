<script lang="ts">
import ChartColumn from '@lucide/svelte/icons/chart-column';
import Button from '#lib/components/ui/button/button.svelte';
import Checkbox from '#lib/components/ui/checkbox/checkbox.svelte';
import Input from '#lib/components/ui/input/input.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import * as ToggleGroup from '#lib/components/ui/toggle-group';
import {
  clearDataBudget,
  type DataUsageBudget,
  type DataUsageView,
  fetchDataUsage,
  saveDataBudget,
} from '../api/data-usage';
import { getDataUsageQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import {
  bytesToGib,
  dailyTraffic,
  dayFrame,
  dayUplinks,
  gibToBytes,
  recentEvents,
  uplinkTotals,
  usedPercent,
} from '../data-usage';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import { summarize } from '../stats-history';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import GroupHeading from '../ui/GroupHeading.svelte';
import LoadState from '../ui/LoadState.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import type { StatusKind } from '../ui/status';
import TimeSeriesChart from '../ui/TimeSeriesChart.svelte';

const ALL_UPLINKS = ['wan', 'wwan', 'usbtether'] as const;
const loader = apiQuery(() => getDataUsageQueryKey(), fetchDataUsage);
const confirm = createConfirm();
let range = $state<'today' | 'billing'>('billing');
const rangeItemClass =
  'data-[state=on]:bg-primary data-[state=on]:text-primary-foreground data-[state=on]:hover:bg-primary/90 data-[state=on]:hover:text-primary-foreground';

let form = $state({
  enabled: false,
  gib: 10,
  warn: 80,
  startDay: 1,
  uplinks: [...ALL_UPLINKS] as string[],
});
let filled = false;
let busy = $state(false);

// Fill the form once per load; a later reload must not wipe edits.
$effect(() => {
  const b = loader.data?.budget;
  if (!b || filled) return;
  filled = true;
  form = {
    enabled: b.enabled,
    gib: b.limit_bytes > 0 ? bytesToGib(b.limit_bytes) : 10,
    warn: b.warn_percent,
    startDay: b.start_day,
    uplinks: [...b.uplinks],
  };
});

const stateKind: Record<DataUsageView['budget_state'], StatusKind> = {
  off: 'neutral',
  ok: 'ok',
  warning: 'warn',
  exceeded: 'danger',
  unreadable: 'warn',
};

function stateText(v: DataUsageView): string {
  switch (v.budget_state) {
    case 'off':
      return m.usage_budget_off();
    case 'unreadable':
      return m.usage_budget_unreadable();
    default:
      return m.usage_budget_used({
        used: formatBytes(v.budget_used_bytes),
        limit: formatBytes(v.budget.limit_bytes),
        percent: usedPercent(v.budget_used_bytes, v.budget.limit_bytes),
      });
  }
}

function describe(title: string, values: readonly (number | null)[]): string {
  const s = summarize(values);
  if (!s) return `${title}: ${m.history_no_values()}`;
  return m.history_summary({
    title,
    min: formatBytes(s.min),
    max: formatBytes(s.max),
    last: formatBytes(s.last),
  });
}

function when(at: number): string {
  return new Date(at * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}

async function finish(
  action: () => Promise<{ view: DataUsageView } | { error: string }>,
  done: string,
) {
  busy = true;
  const result = await action();
  busy = false;
  if ('error' in result) {
    notify.error(result.error);
    return;
  }
  notify.success(done);
  filled = false;
  void invalidate(getDataUsageQueryKey());
}

function save(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  const budget: DataUsageBudget = {
    enabled: form.enabled,
    limit_bytes: form.enabled ? gibToBytes(form.gib) : 0,
    warn_percent: form.warn,
    start_day: form.startDay,
    uplinks: ALL_UPLINKS.filter((u) => form.uplinks.includes(u)),
  };
  void finish(() => saveDataBudget(budget), m.usage_budget_saved());
}

async function reset() {
  const ok = await confirm.ask({
    title: m.usage_reset_title(),
    description: m.usage_reset_body(),
    action: m.usage_reset(),
    tone: 'danger',
  });
  if (ok && !busy) void finish(clearDataBudget, m.usage_reset_done());
}
const formId = $props.id();
</script>

<Section title={m.usage_title()} description={m.usage_intro()}>
  <LoadState {...loadView(loader)}>
    {#if loader.data}
      {@const v = loader.data}
      {@const period = range === 'today' ? v.today : v.billing_period}
      {@const frame = dayFrame(v.days)}
      <div class="flex flex-col gap-4">
        <div class="flex flex-wrap items-center gap-2">
          <Status kind={stateKind[v.budget_state]}>{stateText(v)}</Status>
          {#if v.budget_state === 'unreadable'}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={reset}>{m.usage_reset()}</Button>
          {/if}
          {#if v.persistence === 'degraded'}
            <Status kind="warn">{m.history_not_saved()}</Status>
          {/if}
        </div>
        <ToggleGroup.Root
          type="single"
          variant="outline"
          size="sm"
          spacing={2}
          aria-label={m.usage_range_label()}
          bind:value={
            () => range,
            (next) => {
              if (next) range = next as typeof range;
            }
          }
        >
          {#each [['today', m.usage_today()], ['billing', m.usage_billing()]] as const as [key, text] (key)}
            <ToggleGroup.Item value={key} class={rangeItemClass}>{text}</ToggleGroup.Item>
          {/each}
        </ToggleGroup.Root>
        <p class="text-sm text-muted-foreground">{m.usage_period({ start: period.start, end: period.end })}</p>
        {#if period.uplinks.length === 0}
          <EmptyState icon={ChartColumn} title={m.usage_none()} />
        {:else}
          <dl class="grid gap-1 text-sm">
            {#each uplinkTotals(period.uplinks) as row (row.name)}
              <div class="flex justify-between gap-2">
                <dt>{row.name}</dt>
                <dd class="tabular-nums">
                  {m.usage_row({ total: formatBytes(row.total), rx: formatBytes(row.rx), tx: formatBytes(row.tx) })}
                </dd>
              </div>
            {/each}
          </dl>
        {/if}
        {#if frame}
          <dl class="grid gap-4">
            {#each dayUplinks(v.days) as name (name)}
              {@const daily = dailyTraffic(v.days, name)}
              <div>
                <dt class="text-sm">{m.usage_daily({ uplink: name })}</dt>
                <dd>
                  <TimeSeriesChart
                    timestamps={daily.timestamps}
                    series={[
                      { id: 'rx', label: m.chart_down(), tone: 'accent', values: daily.rx },
                      { id: 'tx', label: m.chart_up(), tone: 'ok', values: daily.tx },
                    ]}
                    window={frame}
                    unit="bytes"
                    timeAxis="days"
                    utc={true}
                    label={m.usage_daily({ uplink: name })}
                    summary={`${describe(m.chart_down(), daily.rx)}; ${describe(m.chart_up(), daily.tx)}`}
                  />
                </dd>
              </div>
            {/each}
          </dl>
        {/if}

        <div class="flex flex-col gap-2 border-t border-border pt-4">
          <GroupHeading label={m.usage_uptime_title({ days: Math.round(v.retention_hours / 24) })} />
          {#each v.uptime.availability as a (a.name)}
            <p class="text-sm">{m.usage_availability({ uplink: a.name, percent: usedPercent(a.up_samples, a.samples) })}</p>
          {/each}
          {#if v.uptime.events.length === 0}
            <p class="text-sm text-muted-foreground">{m.usage_no_events()}</p>
          {:else}
            <ul class="grid gap-1 text-sm">
              {#each recentEvents(v.uptime.events) as e, i (i)}
                <li class="flex justify-between gap-2">
                  <span>
                    {e.kind === 'boot' ? m.usage_event_boot() : e.kind === 'up' ? m.usage_event_up({ uplink: e.uplink ?? '' }) : m.usage_event_down({ uplink: e.uplink ?? '' })}
                  </span>
                  <span class="text-muted-foreground tabular-nums">{when(e.at)}</span>
                </li>
              {/each}
            </ul>
          {/if}
          <p class="text-sm text-muted-foreground">{m.usage_uptime_note()}</p>
        </div>
      </div>
    {/if}
  </LoadState>
</Section>

<Section title={m.usage_budget()} description={m.usage_budget_note()}>
  {#if loader.data}
    <form id={formId} onsubmit={save}>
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
            <label class="flex items-center gap-2 text-sm">
              <Checkbox bind:checked={() => form.uplinks.includes(u), (on) => { form.uplinks = on ? [...form.uplinks, u] : form.uplinks.filter((x) => x !== u); }} disabled={busy} />{u}
            </label>
          {/each}
        {/snippet}
      </SettingsRow>
    </form>
  {/if}
  {#snippet footer()}
    <Button type="submit" form={formId} disabled={busy || !loader.data || form.uplinks.length === 0}>{m.usage_save()}</Button>
  {/snippet}
</Section>
<ConfirmDialog {confirm} />
