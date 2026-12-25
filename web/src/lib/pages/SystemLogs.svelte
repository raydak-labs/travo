<script lang="ts">
import Download from '@lucide/svelte/icons/download';
import RefreshCw from '@lucide/svelte/icons/refresh-cw';
import ScrollText from '@lucide/svelte/icons/scroll-text';
import Search from '@lucide/svelte/icons/search';
import { onDestroy } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as Collapsible from '#lib/components/ui/collapsible';
import Input from '#lib/components/ui/input/input.svelte';
import { getGetSystemLogQueryKey, type LogEntry } from '../api/gen';
import {
  fetchSystemLog,
  LOG_LEVELS,
  type LogLevel,
  levelKind,
  logQuery,
  shortTime,
} from '../api/system-log';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import SelectField from '../ui/SelectField.svelte';

let level = $state<LogLevel | ''>('');
let filter = $state('');
// The query follows the applied filter; typing applies it once the user pauses.
let applied = $state({ lines: 500, level: undefined as LogLevel | undefined, filter: '' });
const log = apiQuery(
  () => getGetSystemLogQueryKey(logQuery(applied)),
  (signal) => fetchSystemLog(applied, signal),
);
let typing: ReturnType<typeof setTimeout> | undefined;
onDestroy(() => clearTimeout(typing));

function apply() {
  clearTimeout(typing);
  applied = { lines: 500, level: level || undefined, filter: filter.trim() };
  void invalidate(getGetSystemLogQueryKey(logQuery(applied)));
}

function onFilterInput() {
  clearTimeout(typing);
  typing = setTimeout(apply, 400);
}

function download() {
  const entries = log.data?.entries ?? [];
  const text = entries
    .map((e) => [e.time, e.level ?? '', e.program ?? '', e.message].join('\t'))
    .join('\n');
  const url = URL.createObjectURL(new Blob([`${text}\n`], { type: 'text/plain' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = 'router-log.txt';
  link.click();
  URL.revokeObjectURL(url);
}

/** Only lines worth reading stand out; a chip per line would mark every one of them. */
function levelClass(level: LogEntry['level']): string {
  const kind = levelKind(level);
  if (kind === 'danger') return 'font-semibold text-danger';
  return kind === 'warn' ? 'font-semibold text-warn' : 'text-muted-foreground';
}
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_system_logs()} description={m.system_logs_description()}>
    {#snippet actions()}
      <Button variant="outline" size="sm" type="button" disabled={!log.data?.entries.length} onclick={download}><Download aria-hidden="true" />{m.logs_download()}</Button>
    {/snippet}
  </PageHeader>

  <Section title={m.logs_title()} description={m.logs_intro()}>
    <div class="flex flex-wrap items-center gap-2">
      <SelectField bind:value={level} aria-label={m.logs_level()} class="w-48" onchange={apply}
        options={[{ value: '', label: m.logs_level_all() }, ...LOG_LEVELS.map((option) => ({ value: option, label: m.logs_level_at_least({ level: option }) }))]} />
      <div class="relative min-w-40 flex-1">
        <Search aria-hidden="true" size={16} class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-muted-foreground" />
        <Input class="pl-8" type="search" bind:value={filter} oninput={onFilterInput} maxlength={128} autocomplete="off" spellcheck={false}
          aria-label={m.logs_search()} placeholder={m.logs_filter_hint()} />
      </div>
      <Button variant="ghost" size="icon" type="button" aria-label={m.logs_refresh()} onclick={apply}><RefreshCw aria-hidden="true" size={16} /></Button>
    </div>

    <LoadState {...loadView(log)}>
      {#if log.data}
        {#if log.data.entries.length === 0}
          <EmptyState icon={ScrollText} title={m.logs_empty()} />
        {:else}
          <ol class="max-h-[60vh] overflow-y-auto rounded-md border border-border font-mono text-xs" aria-label={m.logs_title()}>
            {#each log.data.entries as entry, i (i)}
              <li class="border-b border-border last:border-b-0">
                <Collapsible.Root class="group/entry">
                  <Collapsible.Trigger
                    type="button"
                    class="flex w-full cursor-pointer flex-wrap items-center gap-x-2 gap-y-0.5 px-3 py-1 text-left hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none sm:flex-nowrap"
                  >
                    <span class="shrink-0 text-muted-foreground tabular-nums">{shortTime(entry.time)}</span>
                    <span class="w-12 shrink-0 {levelClass(entry.level)}">{entry.level}</span>
                    {#if entry.program}<span class="w-28 shrink-0 truncate font-semibold">{entry.program}</span>{/if}
                    <span class="min-w-0 group-data-[state=open]/entry:hidden max-sm:line-clamp-2 max-sm:basis-full max-sm:break-words sm:flex-1 sm:truncate">{entry.message}</span>
                  </Collapsible.Trigger>
                  <Collapsible.Content class="px-3 pb-2 break-all whitespace-pre-wrap">
                    {entry.message}
                  </Collapsible.Content>
                </Collapsible.Root>
              </li>
            {/each}
          </ol>
          {#if log.data.truncated}
            <p class="text-sm text-muted-foreground">{m.logs_truncated({ count: log.data.entries.length })}</p>
          {/if}
        {/if}
      {/if}
    </LoadState>
  </Section>
</div>
