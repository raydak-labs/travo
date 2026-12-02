import './api/client';
import { client } from './api/client';
import { getUplinkPriority, type TxnBody } from './api/gen';
import type { Client } from './api/gen/client';
import { APIRequestError } from './api/request';
import { failoverRolledBack, type Uplink } from './failover';
import { m } from './paraglide/messages.js';

export async function fetchUplinkPriority(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getUplinkPriority({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.uplink_priority_unavailable(), response?.status);
  }
  return data;
}

/** True when two uplink orders are identical. */
export function sameUplinkOrder(a: readonly Uplink[], b: readonly Uplink[]): boolean {
  return a.length === b.length && a.every((u, i) => u === b[i]);
}

/** Rollback message for an uplink priority change; names any failover probe check if reported. */
export function uplinkPriorityRolledBack(result: Pick<TxnBody, 'reason' | 'detail'>): string {
  if (result.reason) return failoverRolledBack(result);
  return m.uplink_priority_rolled_back();
}

/** Maps a refused PUT /uplinks/priority to its message. */
export function uplinkPriorityRefusal(code: string | undefined): {
  message?: string;
  error?: string;
} {
  switch (code) {
    case 'uplink_priority_no_change':
      return { message: m.uplink_priority_no_change() };
    case 'validation':
      return { error: m.uplink_priority_invalid() };
    case 'failover_conflict':
      return { error: m.failover_conflict() };
    case 'transaction_pending':
      return { error: m.vpn_tunnel_busy() };
    default:
      return { error: m.uplink_priority_failed() };
  }
}
