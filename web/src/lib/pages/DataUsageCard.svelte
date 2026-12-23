<script lang="ts">
import ChartColumn from '@lucide/svelte/icons/chart-column';
import { slide } from 'svelte/transition';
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
import { uplinkTotals, usagePeriod, usedPercent } from '../data-usage';
import { formatBytes } from '../format';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView, queryClient } from '../query';
import { uplinkLabel } from '../topology-labels';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import { motion } from '../ui/motion';
import Notice from '../ui/Notice.svelte';
import RangeToggle from '../ui/RangeToggle.svelte';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';
import DataBudgetDialog from './DataBudgetDialog.svelte';
import DataUsageDetails from './DataUsageDetails.svelte';

const loader = apiQuery(() => getGetDataUsageQueryKey(), fetchDataUsage);
const confirm = createConfirm();
let range = $state<'today' | 'billing'>('billing');

let editing = $state(false);
let detailsOpen = $state(false);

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
});
const busy = $derived(saveBudget.isPending || clearBudget.isPending);

function budgetText(v: DataUsageView): string {
  return m.usage_budget_used({
    used: formatBytes(v.budget_used_bytes),
    limit: formatBytes(v.budget.limit_bytes),
    percent: usedPercent(v.budget_used_bytes, v.budget.limit_bytes),
  });
}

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

<Section title={m.usage_title()} description={m.usage_intro()} info={m.usage_info()}>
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
        {#if detailsOpen}<div transition:slide={motion()}><DataUsageDetails view={v} /></div>{/if}
        <div class="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" type="button" aria-expanded={detailsOpen} onclick={() => { detailsOpen = !detailsOpen; }}>
            {detailsOpen ? m.usage_details_hide() : m.usage_details_show()}
          </Button>
          {#if v.budget_state !== 'unreadable'}
            <Button variant="outline" size="sm" type="button" disabled={busy} onclick={() => { editing = true; }}>{v.budget.enabled ? m.usage_budget_edit() : m.usage_budget_set()}</Button>
          {/if}
        </div>
      </div>
    {/if}
  </LoadState>
</Section>

{#if editing && loader.data}
  <DataBudgetDialog budget={loader.data.budget} {busy} save={(budget) => saveBudget.mutate(budget)} close={() => { editing = false; }} />
{/if}
<ConfirmDialog {confirm} />
