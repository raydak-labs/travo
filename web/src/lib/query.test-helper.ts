import type { QueryKey } from '@tanstack/svelte-query';
import { queryClient } from './query';

// clear() empties the caches but keeps per-key defaults, so seeded keys are reset by hand.
const seededKeys: QueryKey[] = [];

function seedDefaults(key: QueryKey, defaults: { retryOnMount?: boolean }): void {
  seededKeys.push(key);
  queryClient.setQueryDefaults(key, { staleTime: Number.POSITIVE_INFINITY, ...defaults });
}

/** Puts a fresh value in the cache so a rendered query shows it without a request. */
export function seedQuery(key: QueryKey, data: unknown): void {
  seedDefaults(key, {});
  queryClient.setQueryData(key, data);
}

/** Puts a failed read in the cache, with `data` as the last known value when given. */
export function seedQueryError(key: QueryKey, message: string, data?: unknown): void {
  seedDefaults(key, { retryOnMount: false });
  queryClient
    .getQueryCache()
    .build(queryClient, { queryKey: key })
    .setState({
      status: 'error',
      error: new Error(message),
      data,
      dataUpdatedAt: data === undefined ? 0 : Date.now(),
      fetchStatus: 'idle',
    });
}

export function resetQueries(): void {
  for (const key of seededKeys.splice(0)) queryClient.setQueryDefaults(key, {});
  queryClient.clear();
}
