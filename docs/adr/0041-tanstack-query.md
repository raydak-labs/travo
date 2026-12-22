# 0041 TanStack Query for server state

Status: accepted; amends the state layer of [0004](0004-frontend-stack.md); query keys come from Orval since [0046](0046-orval-client.md)

## Context

Pages read the API through `createLoader` (`web/src/lib/ui/loader.svelte.ts`): one loader per read, a fixed abort timeout, optional polling, and a manual `retry()` after each change. Each page refreshed what it changed by hand, and two components reading the same endpoint sent two requests.

## Decision

Use `@tanstack/svelte-query` 6 with one `QueryClient` (`web/src/lib/query.ts`, `retry: false`):

- Query keys are generated from the spec by the Hey API `@tanstack/svelte-query` plugin (`web/openapi-ts.config.ts`, `api/gen/@tanstack/svelte-query.gen.ts`), so the Go handlers stay the single source.
- `apiQuery(key, fetch, interval?)` keeps the `api/*.ts` wrapper as the query function, because the wrappers map refusal codes to localized messages, and the generated query functions throw the raw error body. A one-off read aborts after 5 s, a poll after two intervals, as before. A one-off read is not kept after its page unmounts (`gcTime: 0`): forms fill from their first value, and a cached one could be outdated. Query keeps the longest `gcTime` of all observers of a key, so a form must not read a key that a polling view also reads.
- Reads never pause offline (`networkMode: 'always'`: the router answers on the LAN whatever the browser reports), and nothing refetches on window focus or reconnect, as with the old loader. Each reload hands out a new object (no structural sharing) so forms refill after a rollback to equal data. Login and expiry clear the cache.
- `loadView(query)` gives `LoadState` its `status`, `retry` and `stale`; a retry after an error shows the loading state again.
- A mutation invalidates the keys it changes instead of calling `retry()`.
- Tests seed the cache (`query.test-helper.ts`) instead of mocking the loader.

The dashboard's SSE store (`dashboard-events.svelte.ts`) stays as it is: it owns one stream per session generation, versions each source so a push supersedes an in-flight read, and falls back to polling while disconnected. Writing those values into the query cache would add observers on the dashboard without removing that ownership logic.

## Mutations

Single-request saves and deletes use `apiMutation` (`web/src/lib/query.ts`, built on `createMutation` with the same `queryClient` and `networkMode: 'always'`). Each `api/` wrapper still returns `{ error }` or data without throwing; `apiMutation` converts `{ error }` into a mutation failure, ignores overlapping submits while `isPending`, drives the progress/success/error toasts via `notify`, and invalidates the listed query keys on success. Pages bind `disabled={mutation.isPending}` and call `mutation.mutate(...)`.

Forms that fill once per load and refill after a save use `formFrom(query, fill)` (`web/src/lib/form.svelte.ts`) so a background reload never wipes edits and a save refills once the invalidated query settles with a new reference.

Guarded transactions (`createTunnelControl`: apply, confirm, rollback) and multi-step poll flows stay outside `createMutation`: they span several requests and a confirmation window rather than a single mutation.

## Consequences

- `createLoader` is gone; Query handles polling, request dedup across components, and invalidation.
- `@tanstack/svelte-query` is in the build (`mise run analyze` shows its share).
