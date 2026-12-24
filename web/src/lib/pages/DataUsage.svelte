<script lang="ts">
import ChartColumn from '@lucide/svelte/icons/chart-column';
import Button from '#lib/components/ui/button/button.svelte';
import Progress from '#lib/components/ui/progress/progress.svelte';
import {
  clearDataBudget,
  type DataUsageBudget,
  type DataUsageView,
  fetchDataUsage,
  saveDataBudget,
} from '../api/data-usage';
import { getGetDataUsageQueryKey } from '../api/gen';
import { budgetText, uplinkTotals, usagePeriod, usedPercent } from '../data-usage';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView, queryClient } from '../query';
import { uplinkLabel } from '../topology-labels';
import Columns from '../ui/Columns.svelte';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import Notice from '../ui/Notice.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import RangeToggle from '../ui/RangeToggle.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import DataBudgetDialog from './DataBudgetDialog.svelte';
import DataUsageCharts from './DataUsageCharts.svelte';
import DataUsageLog from './DataUsageLog.svelte';

const loader = apiQuery(() => getGetDataUsageQueryKey(), fetchDataUsage);
const confirm = createConfirm();
let range = $state<'today' | 'billing'>('billing');

let editing = $state(false);

const saved = { invalidate: [getGetDataUsageQueryKey()] };
const saveBudget = apiMutation<DataUsageBudget, { view: DataUsageView }>({
  ...saved,
  fn: (budget) => saveDataBudget(budget),
  success: () => m.usage_budget_saved(),
  onSuccess: ({ view }) => {
    // Reopening before the reread finishes must start from what was just saved.
    queryClient.setQueryData<DataUsageView>([...getGetDataUsageQueryKey()], view);
    editing = false;
  },
});
const clearBudget = apiMutation<void, { view: DataUsageView }>({
  ...saved,
  fn: () => clearDataBudget(),
  success: () => m.usage_reset_done(),
  onSuccess: ({ view }) => {
    queryClient.setQueryData<DataUsageView>([...getGetDataUsageQueryKey()], view);
  },
});
const busy = $derived(saveBudget.isPending || clearBudget.isPending);

async function reset() {
  const ok = await confirm.ask({
    title: m.usage_reset_title(),
    description: m.usage_reset_body(),
    action: m.usage_reset(),
    tone: 'danger',
  });
  if (ok) clearBudget.mutate();
}
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.usage_title()} description={m.usage_intro()}>
    {#snippet actions()}
      {#if loader.data && loader.data.budget_state !== 'unreadable'}
        <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => { editing = true; }}>{loader.data.budget.enabled ? m.usage_budget_edit() : m.usage_budget_set()}</Button>
      {/if}
    {/snippet}
  </PageHeader>
  <Columns>
    {#snippet first()}
      <Section title={m.usage_totals()} info={m.usage_info()}>
        {#snippet actions()}
          <RangeToggle label={m.usage_range_label()} bind:value={range}
            options={[{ value: 'today', label: m.usage_today() }, { value: 'billing', label: m.usage_billing() }]} />
        {/snippet}
        <LoadState {...loadView(loader)}>
          {#if loader.data}
            {@const v = loader.data}
            {@const period = range === 'today' ? v.today : v.billing_period}
      <div class="flex flex-col gap-4">
        {#if v.persistence === 'degraded'}
          <Notice tone="warn" role="status" title={m.history_not_saved()}>{m.usage_not_saved()}</Notice>
        {/if}
        {#if v.budget_state === 'unreadable'}
          <Notice tone="warn" role="status">
            {m.usage_budget_unreadable()}
            {#snippet actions()}
              <Button variant="outline" size="sm" type="button" disabled={busy} onclick={reset}>{m.usage_reset()}</Button>
            {/snippet}
          </Notice>
        {:else if v.budget_state !== 'off'}
          <div class="flex flex-col gap-2">
            <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
              <span class="font-medium">{m.usage_budget()}</span>
              {#if v.budget_state === 'ok'}
                <span class="text-muted-foreground tabular-nums">{budgetText(v)}</span>
              {:else}
                <Status kind={v.budget_state === 'exceeded' ? 'danger' : 'warn'}>{budgetText(v)}</Status>
              {/if}
            </div>
            <Progress value={Math.min(100, usedPercent(v.budget_used_bytes, v.budget.limit_bytes))} aria-label={m.usage_budget()} />
            {#if v.budget.uplinks.length < 3}
              <p class="text-sm text-muted-foreground">{m.usage_budget_counts({ uplinks: v.budget.uplinks.map(uplinkLabel).join(', ') })}</p>
            {/if}
          </div>
        {/if}
        <p class="text-sm text-muted-foreground">{usagePeriod(period.start, period.end)}</p>
        {#if period.uplinks.length === 0}
          <EmptyState icon={ChartColumn} title={m.usage_none()} />
        {:else}
          <dl class="grid gap-3 text-sm">
            {#each uplinkTotals(period.uplinks) as row (row.name)}
              <div class="flex justify-between gap-2">
                <dt>{uplinkLabel(row.name)}</dt>
                <dd class="text-right tabular-nums">
                  <div class="font-medium">{formatBytes(row.total)}</div>
                  <div class="text-muted-foreground">{m.usage_split({ rx: formatBytes(row.rx), tx: formatBytes(row.tx) })}</div>
                </dd>
              </div>
            {/each}
          </dl>
        {/if}
      </div>
          {/if}
        </LoadState>
      </Section>
      {#if loader.data}
        <Section title={m.usage_uptime_title({ days: Math.round(loader.data.retention_hours / 24) })} info={m.usage_uptime_note()}>
          <DataUsageLog view={loader.data} />
        </Section>
      {/if}
    {/snippet}
    {#snippet second()}
      {#if loader.data && loader.data.days.length > 0}
        <Section title={m.usage_per_day()}><DataUsageCharts view={loader.data} /></Section>
      {/if}
    {/snippet}
  </Columns>
</div>

{#if editing && loader.data}
  <DataBudgetDialog budget={loader.data.budget} {busy} save={(budget) => saveBudget.mutate(budget)} close={() => { editing = false; }} />
{/if}
<ConfirmDialog {confirm} />
