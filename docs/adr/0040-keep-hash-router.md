# 0040 Keep the hash router instead of SvelteKit, for now

Status: superseded by [0042](0042-sveltekit-hash-router.md)

## Context

The SPA routes with `web/src/lib/router.ts` (route table, legacy-path redirects, auth guard, nav groups), `router.svelte.ts` (hash listener) and `pages/lazy.ts` plus `PageHost.svelte` (one chunk per route). #318 asked to evaluate SvelteKit 3 (`@sveltejs/kit` 3.4.1 is `latest`) with `adapter-static` and `sveltekit({ router: { type: 'hash' } })`.

What adoption would need:

- **Nested static paths.** `internal/static` serves one flat path segment (`servable` is `^/[A-Za-z0-9][A-Za-z0-9._-]*$`) and marks a file immutable by a `-<8 chars>.<ext>` suffix. Kit always writes split assets to `<appDir>/immutable/{entry,chunks,nodes,assets}/` with `.<hash>.` names; `appDir` only renames the folder. `output.bundleStrategy: 'single'` is still nested; `'inline'` is flat but puts all JS and CSS into `index.html`, which is served `no-store`, so it loses route splitting (ADR 0004, 0038) and caching. So the daemon's handler needs an allow-list for `<appDir>/immutable/**` and Kit's hash pattern: a contained Go change.
- **Self-update.** The stager of every released version accepts only flat UI members under `root/www/travo/` (`internal/updatestage/archive.go`, same in v0.15.0) and at most 256 archive members; the update worker copies one flat directory (`internal/updateapply/files.go`), and `packaging/install.sh` prunes one level. A nested UI would be refused by the Update button of every existing install. So a move needs a bridge release first that accepts a nested UI tree and more members, and Kit ships one release later.
- **CSP.** The daemon already takes any list of hashes from `csp.json` (`static.LoadHashes`); only `web/scripts/csp-hash.mjs` insists on exactly one inline script. Hashing every inline script of `index.html` (theme plus Kit's bootstrap) is a small build change. This is not a blocker.
- Hash mode rejects the `prerender` and `ssr` page options, so Kit brings no prerendering here.
- The guard and redirects are pure functions with tests; a `+layout.ts` could call the same functions.

What keeping the own router costs:

- A route is registered by hand in `Route`, `PATHS`, `NAV_GROUPS` (`router.ts`), `pages` (`lazy.ts`) and the nav labels in `App.svelte`; links are strings, not typed.
- Query flags (`?connect`) are parsed by hand; parameterised routes would need own matching.
- No navigation lifecycle (`beforeNavigate` for unsaved forms, scroll restoration, focus reset on navigation, chunk preloading on hover) and no nested layouts: `{#key shown}` remounts the whole page on every navigation.
- Hash listening, chunk retry and `PageHost` stay project code.

## Decision

Keep the current router in #318. Moving to Kit means a new static handler allow-list verified on the router, a CSP build change, and a rewrite of the shell and every route at the same time as the Query and component migration of #318. That is a separate change with its own hardware check, not a blocker in principle.

## Consequences

- No `@sveltejs/kit` dependency; `dist/` stays flat and the daemon's static handler stays unchanged.
- Adopting Kit is a follow-up: a bridge release for self-update (nested UI tree, member limit, recursive prune), then allow-list `<appDir>/immutable/**` in `internal/static`, hash all inline scripts in `csp-hash.mjs`, move routes to `src/routes`, and keep `guard()` as the layout check. Do it when a costs item above starts to hurt, for example the first parameterised route or an unsaved-form warning.
