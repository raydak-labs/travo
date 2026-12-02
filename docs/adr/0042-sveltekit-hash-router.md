# 0042 SvelteKit hash router; one-time install.sh update from 0.15.x

Status: accepted; supersedes [0040](0040-keep-hash-router.md); amends [0004](0004-frontend-stack.md) (routing, code splitting), [0007](0007-distribution-and-self-update.md) and [0032](0032-self-update-forward-compatibility.md) (UI tree, one known break), [0038](0038-uplot-history-charts.md) (chunk and CSS naming)

## Context

[0040](0040-keep-hash-router.md) kept the own hash router and listed what a move to SvelteKit 3 costs: nested static paths in the daemon, a CSP build change, every route rewritten, and self-update, because every released stager accepts only a flat UI directory with at most 256 archive members. The costs of the own router (routes registered in four places, untyped links, no navigation lifecycle, project code for hash listening and chunk loading) remained. The operator chose to ship Kit directly instead of a bridge release first, and to accept a single install.sh update for existing installs.

## Decision

**Web (`web/`).** `@sveltejs/kit` 3.4.1 with `@sveltejs/adapter-static` 4.0.1, configured in `vite.config.ts`: `router: { type: 'hash' }` (no SSR or prerendering: hash mode rejects those page options), `appDir: 'app'`, `adapter({ pages: 'dist' })`, and `version.name` from `VERSION` (`dev` otherwise), because Kit's default build timestamp would break reproducible tarballs. App code imports `src/lib` as `#lib` through the `imports` field in `package.json`, which replaces the `$lib` alias Kit 3 deprecated; `tsconfig.json` repeats it under `paths` because TypeScript does not add file extensions to subpath-import targets, and `components.json` points the shadcn-svelte aliases there too. `index.html` became `src/app.html` with the same inline theme script; `public/` became `static/`.

- Routes are folders under `src/routes/`, one `+page.svelte` each rendering the existing component from `src/lib/pages/`, so page tests are unchanged. `Route` is Kit's `RouteId` (`/`, `/vpn/wireguard`, …); `ROUTE_LIST` must list every route id or the type check fails. Links are `href(route)`, typed by `RouteId`. Kit's `resolve()` gives the same `#/path` in the browser, but its server implementation (used by the server-rendered page tests) ignores hash routing and drops the `#`.
- Legacy paths (`#/network` → LAN, `#/network/wan` → Internet, `#/system/leds`, …) and unknown paths (→ dashboard) are the universal `reroute` hook (`src/hooks.ts`, `routeFor`). Like the old `parseHash`, the address bar keeps the path as typed.
- The root layout (`src/routes/+layout.svelte`) is the old `App.svelte` shell: sidebar, phone nav sheet (contract of [0004](0004-frontend-stack.md)), header, banners, toaster, dashboard SSE owner. It runs the same `guard(session.state, route)` and returnTo logic and redirects with `goto(..., { replace: true })`. While a redirect is pending it shows the loading state, so a guarded page never renders.
- The phone nav sheet and header menu still load on demand through `lib/ui/lazy.ts` and `LazyHost.svelte` (formerly `pages/lazy.ts` and `PageHost.svelte`). The route table `pages`, `router.svelte.ts` and `navigate.ts` are gone.
- `?connect` is read from `page.url.hash` and dropped with `goto(href('/internet'), { replace: true, reset: false })`.
- Code splitting is Kit's: one node chunk per route plus shared chunks. uPlot stays a dynamic import ([0038](0038-uplot-history-charts.md)). Kit names chunks by hash only, so `e2e-charts.mjs` finds the uPlot chunk in `.svelte-kit/output/client/.vite/manifest.json`. CSS is split per route: uPlot's CSS now arrives with the Dashboard and Internet routes instead of the shell stylesheet.
- `csp-hash.mjs` hashes every inline `<script>` of the built `index.html` (theme and Kit's bootstrap) into `csp.json` and fails the build when there is none, or when a `<script` opening is not a complete element. Without `csp.json` the daemon still sends no hashes, and both scripts are blocked. Before, only the theme was lost; now the app does not start, which still fails closed.

**Daemon static handler (`internal/static`).** Besides `/` and the top-level files it already served, the handler serves exactly `app/version.json` (`no-cache`) and `app/immutable/{entry,chunks,nodes,assets}/[name.]<8-char hash>.<ext>` (`public, max-age=31536000, immutable`). `static.IsAppFile` is that rule, and the update stager uses it too. Every path segment starts with a letter, digit, `_` or `-`, so `..` and hidden files never match. Files are opened through an `os.Root` per request, so a symlinked folder cannot lead out of the UI directory. A new root is opened for each request because an update replaces the directory by rename. Top-level files are no longer marked immutable by a `-<hash>` suffix: Kit writes no hashed files there. Kit fetches `app/version.json` on focus and after a failed chunk load. A tab left open across a self-update sees the new version and reloads instead of failing on a removed chunk.

**Self-update and install.** Starting with this release:

- The stager (`internal/updatestage`) accepts top-level UI members as before, plus nested members that `static.IsAppFile` allows (with or without `.gz`). `maxMembers` went from 256 to 1024. The first Kit tarball has 304 members (293 under `root/www/travo/`), so the limit allows about 3.4 times that.
- The update worker (`internal/updateapply`) lists, copies, sizes (one block per folder) and restores the UI as a tree of plain folders and regular files. It refuses symlinks, special files and names with a leading dot or a line break. The same code builds `rollback/ui` and `.old/ui`.
- `install.sh` prunes unlisted files at any depth below `/www/travo`, then the folders left empty.

**One-time break.** A self-update runs the installed release's stager. Every stager up to and including 0.15.x refuses this tarball: its nested UI members fail the flat-name rule, and with 304 members it is over the old limit of 256 too. On **System → Firmware**, **Verify package** answers 502 `stage_failed`, and the page shows "Could not verify the release package." Nothing is written. Affected installs re-run the install command from the README once with this release. Settings and services are kept, as for 0.1.0 in [0032](0032-self-update-forward-compatibility.md). `scripts/test-package.sh` names the transition: when the previous release is `v0.15.*`, it expects that stager to refuse (ADR 0042), and fails if it accepts. The next release is checked normally again.

## What changed for users

URLs, pages, guard decisions, returnTo, nav and the legacy paths are the same. `e2e-auth.mjs` checks the deep link, legacy path, unknown path and `?connect`, and all 154 screenshots match the previous build. Differences:

- Moving to an unvisited route keeps the old page until the new route's chunk has loaded, then switches. Before, a skeleton showed in place of the page. A failed chunk load makes Kit check `app/version.json` and then reload the page or show its error page. Before, an inline error offered Retry.
- Signed out, the requested route's chunk downloads before the guard redirects (it is not mounted).
- Links preload their route's code on hover (`data-sveltekit-preload-data="hover"`).
- First load: 49 files instead of 2 (Kit's modulepreloads; all immutable after that). The shell is 143.9 KB gzip instead of 116.6 KB and the total is 387.5 KB instead of 357.7 KB (`size-report.mjs`, against 10f23840). [0036](0036-no-ui-size-limits.md) sets no limit.
- Installs on 0.15.x or earlier update once with `install.sh` (above).

## Consequences

- A route is a folder plus a `ROUTE_LIST` entry (type-checked) and, for the nav, one entry in the shell. Kit provides `beforeNavigate`, scroll and focus handling, and nested layouts if a page needs them.
- `svelte-kit sync` runs in `postinstall` and before `svelte-check`. Generated files live in `web/.svelte-kit/` (git-ignored, excluded from biome).
- `runed` 0.35.1 declares an optional peer `@sveltejs/kit@^2.21`; pnpm warns, and no Kit-specific runed API is used.
- The nested static paths, the CSP hashes and the update to and from a nested UI need the router: hardware playbook in [testing.md](../testing.md).
