# 0040 Keep the hash router instead of SvelteKit

Status: accepted

## Context

The SPA routes with `web/src/lib/router.ts` (route table, legacy-path redirects, auth guard, nav groups), `router.svelte.ts` (hash listener) and `pages/lazy.ts` plus `PageHost.svelte` (one chunk per route). #318 asked to evaluate SvelteKit 3 (`@sveltejs/kit` 3.4.1 is `latest`) with `adapter-static` and `sveltekit({ router: { type: 'hash' } })`, which would bring file routes, per-route splitting and typed links.

What the daemon and build rely on:

- `internal/static` serves only one flat path segment (`servable` is `^/[A-Za-z0-9][A-Za-z0-9._-]*$`) and marks a file immutable by its `-<8 chars>.<ext>` hash suffix. Kit writes its client to `_app/immutable/{entry,chunks,nodes,assets}/`: nested, and with a leading underscore the pattern rejects.
- `web/scripts/gzip-dist.mjs` hashes the one inline script of `dist/index.html` into `csp.json`, which the daemon turns into its `script-src`. Kit's static shell starts the app from its own inline bootstrap script, which changes per build and comes with Kit's own CSP mode.
- Hash mode rejects the `prerender` and `ssr` page options, so Kit would add no prerendering here; the gain is file routes and typed links.
- The guard (`guard(session.state, route)`) and old-path redirects are pure functions with tests; in Kit they would become `+layout.ts` load logic.

## Decision

Keep the current router. Adopting Kit would need a nested-path static handler with a new allow-list, a different CSP source, and a rewrite of the shell for about 230 lines of router and lazy-loading code that has no open defect. Code splitting per route already exists.

`PageHost` loads its chunk through runed's `resource` instead of the removed `createLoader`.

## Consequences

- No `@sveltejs/kit` dependency; `dist/` stays flat and the daemon's static handler and CSP hash stay unchanged.
- Revisit when the static handler needs nested paths for another reason, or when the route count or typed-link mistakes make the hand-kept `PATHS` table costly.
