import { createQuery, QueryClient, type QueryKey, queryOptions } from '@tanstack/svelte-query';
import { errorMessage, type LoadStatus } from './ui/load-status';

// The router answers on the LAN even when the browser thinks it is offline, so reads never pause.
// No focus or reconnect refetch: a refetch error would swap a form being edited for the error row.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: false,
      networkMode: 'always',
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
    },
  },
});

const ONE_OFF_TIMEOUT_MS = 5_000;

// Not AbortSignal.timeout: its timer is invisible to fake timers, so the abort could not be tested.
async function withTimeout<T>(
  signal: AbortSignal,
  ms: number,
  fetch: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  const controller = new AbortController();
  const timer = setTimeout(
    () => controller.abort(new DOMException('The request timed out', 'TimeoutError')),
    ms,
  );
  try {
    return await fetch(AbortSignal.any([signal, controller.signal]));
  } finally {
    clearTimeout(timer);
  }
}

/** Options for one API read: `fetch` is the `api/` wrapper, `key` the generated `*QueryKey`. */
export function apiQueryOptions<T>(
  queryKey: QueryKey,
  fetch: (signal: AbortSignal) => Promise<T>,
  refetchInterval?: number,
  enabled = true,
) {
  // A poll may run two intervals before it is abandoned; the next tick then starts a fresh one.
  const timeout = refetchInterval === undefined ? ONE_OFF_TIMEOUT_MS : refetchInterval * 2;
  return queryOptions({
    queryKey,
    queryFn: ({ signal }) => withTimeout(signal, timeout, fetch),
    // Forms refill when a reload settles; a shared reference for equal data would skip that.
    structuralSharing: false,
    refetchInterval,
    enabled,
    // A form fills from its first value; a cached one from an earlier visit could be outdated.
    // Query keeps the longest gcTime of a key's observers: a form must not share a polled key.
    gcTime: refetchInterval === undefined ? 0 : undefined,
  });
}

/**
 * A query for one API read. The `api/` wrapper maps refusals to messages, so it stays the fetch;
 * the generated key lets mutations invalidate it.
 */
export function apiQuery<T>(
  key: () => QueryKey,
  fetch: (signal: AbortSignal) => Promise<T>,
  refetchInterval?: number,
  enabled: () => boolean = () => true,
) {
  return createQuery(
    () => apiQueryOptions(key(), fetch, refetchInterval, enabled()),
    () => queryClient,
  );
}

type QueryView<T> = {
  data: T | undefined;
  error: unknown;
  isPending: boolean;
  isError: boolean;
  isFetching: boolean;
  refetch: () => unknown;
};

/** The `LoadState` props for a query: a retry after an error loads again, a background poll does not. */
export function loadView<T>(query: QueryView<T>): {
  status: LoadStatus;
  retry: () => void;
  stale: boolean;
} {
  let status: LoadStatus = { state: 'ready' };
  if (query.isPending || (query.isError && query.isFetching)) status = { state: 'loading' };
  else if (query.isError) status = { state: 'error', message: errorMessage(query.error) };
  return { status, retry: () => void query.refetch(), stale: query.data !== undefined };
}

export function invalidate(...keys: QueryKey[]): Promise<void> {
  return Promise.all(keys.map((queryKey) => queryClient.invalidateQueries({ queryKey }))).then(
    () => undefined,
  );
}
