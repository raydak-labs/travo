import {
  createMutation,
  createQuery,
  type MutationOptions,
  QueryClient,
  type QueryKey,
  queryOptions,
} from '@tanstack/svelte-query';
import { errorMessage, type LoadStatus } from './ui/load-status';
import { notify } from './ui/notify';

// The router answers on the LAN even when the browser thinks it is offline, so reads and writes never pause.
// No focus or reconnect refetch: a refetch error would swap a form being edited for the error row.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: false,
      networkMode: 'always',
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
    },
    mutations: {
      // Nothing reads a finished one again, and it holds what was sent and answered (passwords, tokens).
      // Not 0: a mutation still pending when its page closes would rearm that timer without a pause.
      gcTime: 1_000,
      retry: false,
      networkMode: 'always',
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

export type QueryView<T> = {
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

class MutationRefusal extends Error {}

export type ApiMutationResult<T> = T | { error: string };

export type ApiMutationConfig<TVars, TData> = {
  /** API wrapper call returning data or `{ error }`; expected failures are values, not throws. */
  fn: (vars: TVars) => Promise<ApiMutationResult<TData>>;
  /** Query keys invalidated on success (or on error too when `invalidateOnError` is true). */
  invalidate?: QueryKey[] | ((vars: TVars, data: TData) => QueryKey[]);
  invalidateOnError?: boolean;
  /** Optional toast id so progress, success and error reuse one toast. */
  toastId?: string;
  /** Optional progress toast shown when the mutation starts. */
  progress?: string | ((vars: TVars) => string);
  /** Optional success toast shown when the mutation succeeds. */
  success?: string | ((data: TData, vars: TVars) => string);
  /** Optional hook after success (before invalidation finishes). */
  onSuccess?: (data: TData, vars: TVars) => void;
  /** Optional hook after an error (toast is already shown). */
  onError?: (error: string, vars: TVars) => void;
  /** Optional hook after either outcome (e.g. refreshing an external SSE store). */
  onSettled?: (vars: TVars) => void;
};

/** Options for one single-request save built on TanStack Mutation. */
export function apiMutationOptions<TVars = void, TData = unknown>(
  config: ApiMutationConfig<TVars, TData>,
): MutationOptions<TData, unknown, TVars> {
  return {
    mutationFn: async (vars: TVars) => {
      const result = await config.fn(vars);
      if (
        result !== null &&
        typeof result === 'object' &&
        'error' in result &&
        typeof result.error === 'string'
      ) {
        throw new MutationRefusal(result.error);
      }
      return result as TData;
    },
    onMutate: (vars: TVars) => {
      if (config.progress !== undefined && config.toastId !== undefined) {
        const text =
          typeof config.progress === 'function' ? config.progress(vars) : config.progress;
        notify.progress(text, config.toastId);
      }
    },
    onSuccess: (data: TData, vars: TVars) => {
      if (config.success !== undefined) {
        const text =
          typeof config.success === 'function' ? config.success(data, vars) : config.success;
        if (text) notify.success(text, config.toastId);
      }
      config.onSuccess?.(data, vars);
      if (config.invalidate) {
        const keys =
          typeof config.invalidate === 'function'
            ? config.invalidate(vars, data)
            : config.invalidate;
        void invalidate(...keys);
      }
    },
    onError: (err: unknown, vars: TVars) => {
      const message = err instanceof MutationRefusal ? err.message : errorMessage(err);
      notify.error(message, config.toastId);
      config.onError?.(message, vars);
      if (config.invalidateOnError && Array.isArray(config.invalidate)) {
        void invalidate(...config.invalidate);
      }
    },
    onSettled: (_data: TData | undefined, _error: unknown, vars: TVars) => {
      config.onSettled?.(vars);
    },
  };
}

/**
 * A mutation for one single-request save. Wraps the `api/` result union (`{ error }` or data),
 * deduplicates concurrent submits while pending, shows toasts and invalidates the listed keys.
 */
export function apiMutation<TVars = void, TData = unknown>(
  config: ApiMutationConfig<TVars, TData>,
) {
  const mutation = createMutation<TData, unknown, TVars>(
    () => apiMutationOptions(config),
    () => queryClient,
  );
  return {
    get isPending() {
      return mutation.isPending;
    },
    get isError() {
      return mutation.isError;
    },
    get isSuccess() {
      return mutation.isSuccess;
    },
    get data() {
      return mutation.data;
    },
    get variables() {
      return mutation.variables;
    },
    mutate(vars: TVars) {
      if (mutation.isPending) return;
      mutation.mutate(vars);
    },
    reset() {
      mutation.reset();
    },
  };
}
