import type { QueryKey } from '@tanstack/svelte-query';
import { queryClient } from './query';

/** Puts a fresh value in the cache so a rendered query shows it without a request. */
export function seedQuery(key: QueryKey, data: unknown): void {
  queryClient.setQueryDefaults(key, { staleTime: Number.POSITIVE_INFINITY });
  queryClient.setQueryData(key, data);
}

/** Puts a failed read in the cache, with `data` as the last known value when given. */
export function seedQueryError(key: QueryKey, message: string, data?: unknown): void {
  queryClient.setQueryDefaults(key, { staleTime: Number.POSITIVE_INFINITY, retryOnMount: false });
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
  queryClient.clear();
}
