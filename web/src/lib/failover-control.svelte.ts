import { onDestroy } from 'svelte';
import { enableFailover, getGetFailoverQueryKey } from './api/gen';
import {
  failoverRefusal,
  failoverRolledBack,
  fetchFailover,
  stopFailover,
  type Uplink,
} from './failover';
import { attachGuardedTxn, createGuardedTxn } from './guarded-txn.svelte';
import { m } from './paraglide/messages.js';
import { apiQuery, invalidate } from './query';
import type { createConfirm } from './ui/confirm.svelte';
import { notify } from './ui/notify';
import { sameUplinkOrder } from './uplink-priority';

export type FailoverControl = ReturnType<typeof createFailoverControl>;

/**
 * Failover beside the uplink priority: which uplinks take part, turning it on and off, and applying
 * a changed selection. The order always follows `rank`, the saved priority; without it (loading,
 * unreadable) failover can only be turned off. Call it in a component.
 */
export function createFailoverControl({
  rank,
  label,
  confirm,
}: {
  rank: () => Uplink[] | undefined;
  label: (uplink: Uplink) => string;
  confirm: ReturnType<typeof createConfirm>;
}) {
  const query = apiQuery(() => getGetFailoverQueryKey(), fetchFailover, 5000);
  // The draft selection; undefined follows the saved settings.
  let draft = $state<Uplink[]>();
  let stopping = $state(false);
  const saved = $derived((query.data?.uplinks ?? []) as Uplink[]);
  const known = $derived(rank() !== undefined);
  const selected = $derived(rank()?.filter((u) => (draft ?? saved).includes(u)) ?? saved);
  const dirty = $derived(!sameUplinkOrder(selected, saved));
  // An unfinished change counts as on, so turning it off again retries the cleanup.
  const on = $derived(Boolean(query.data?.enabled || query.data?.running || query.data?.blocked));
  // Applying again is also the retry of an enable that did not finish.
  const canApply = $derived(
    on &&
      known &&
      query.data !== undefined &&
      (dirty || query.data.blocked || !(query.data.active && query.data.running)),
  );
  const txn = createGuardedTxn(
    async (settled) => {
      const applied = draft;
      await invalidate(getGetFailoverQueryKey());
      // After the reread, or the boxes would jump back to the old choice for a moment.
      if (settled && draft === applied) draft = undefined;
    },
    {
      submit: (_input, signal) => enableFailover({ uplinks: selected }, { signal }),
      refusal: failoverRefusal,
      confirmed: m.failover_confirmed,
      rolledBack: failoverRolledBack,
      rollbackFailed: m.failover_rollback_failed,
    },
  );
  attachGuardedTxn('failover', txn, m.failover_applying);
  const request = new AbortController();
  onDestroy(() => {
    request.abort();
  });

  return {
    query,
    get data() {
      return query.data;
    },
    get selected() {
      return selected;
    },
    /** Whether the selection can be changed and applied. */
    get known() {
      return known;
    },
    get dirty() {
      return dirty;
    },
    get on() {
      return on;
    },
    get canApply() {
      return canApply;
    },
    get busy() {
      return txn.busy || stopping;
    },
    pick(next: Uplink[]) {
      draft = next;
    },
    async apply() {
      const ok = await confirm.ask({
        title: m.failover_enable_title(),
        description: m.failover_enable_help({ order: selected.map(label).join(' → ') }),
        action: m.failover_enable(),
      });
      if (ok) void txn.run();
    },
    async stop() {
      const ok = await confirm.ask({
        title: m.failover_disable_title(),
        description: m.failover_disable_help(),
        action: m.failover_disable(),
        tone: 'danger',
      });
      if (!ok || stopping) return;
      stopping = true;
      const result = await stopFailover(request.signal);
      if (request.signal.aborted) return;
      stopping = false;
      if ('error' in result) notify.error(result.error);
      else notify.success(result.message);
      await invalidate(getGetFailoverQueryKey());
    },
  };
}
