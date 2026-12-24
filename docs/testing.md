# Testing

Unit-green does not mean it works. Several real bugs shipped green because a fixture invented a field the device never emits.

## Layers

1. **Unit** with fixtures: verbatim captured device payloads, each with provenance (device, firmware version, date) in `testdata/`. Never hand-write a payload field.
2. **Container integration**: the official `openwrt/rootfs` image (25.12; 24.10 for the opkg adapter) with real `uci`, `ubus`, `rpcd`. Catches mocks that diverge from real semantics.
3. **[Hardware playbook](hardware-playbook.md)** per release on a real device. Some behaviour is provable only there: wireless apply/confirm, lockout, DNS composition with VPN + captive + AdGuard, sysupgrade survival, AdGuard reinstall, watchdog restore.

## Rules

- Mocks reproduce real semantics: `uci set` upserts (a mock that errors on an existing section is a false failure); a mock that ignores the device name is a false pass.
- A constant asserted against itself proves nothing. Check timing budgets against measured latency.
- Test the fail-closed direction explicitly: a broken AP reads DOWN; an unknown caller is refused.
- Property tests for the DNS layer stack (any push/pop order restores base).
- Transaction unit tests stub host-wide `sync` so disk load cannot consume the restore timeout; container and hardware tests use real `sync`.
- They also shrink the watchdog's `sleep`, so its confirm window and arm limit are iteration counts. Both never pass unless a test asks for expiry: a few iterations are over before a loaded runner gets to the next line.
- Table-driven tests for caller classification using real payload shapes.
- No destructive probes (e.g. reboot POST) against an unknown build: GET-only reachability first.
- Verify the running binary is the one under test (path + version) before measuring.

## Contract tests

Scripts parse; guard paths under `/etc/travo-guards/`; every route is in the spec; auth covers every route (walk the live route table); strict-PUT coverage; spec field names match models; no feature writes UCI outside the transaction module; generated files (OpenAPI, TS client) have no diff.

## Pre-commit hook

`mise run check` is the full gate before every commit. For a fast check on staged files only (`gofmt`, `biome check --staged`, and `shellcheck` on staged shell scripts), install a git pre-commit hook backed by the `pre-commit` mise task:

```sh
mise generate git-pre-commit --write --task=pre-commit
```

## Mock mode

`--mock` runs the whole daemon against the mock `Device`, scripted from fixtures. Frontend development needs no device.

## Running the container layer

`mise run test:integration` cross-compiles the `integration`-tagged tests and runs them against real `uci`, `apk` (`openwrt/rootfs:aarch64_generic-25.12.6`) and `opkg` (`openwrt/rootfs:x86-64-24.10.8`, amd64: no arm64 24.10 manifest exists; both pinned in `scripts/lib/openwrt-images.sh`) (needs Docker). A second step boots the image with `/sbin/init` (procd as PID 1, real ubusd/rpcd/netifd) for tests that need procd or netifd. `mise run test:package` builds the release tarball and, in a booted `aarch64_generic-25.12.6` container, runs `install.sh` (refusals, install, health on `:80`, LuCI moved, other listeners intact, a reinstall that drops UI files the release does not list), restarts the container (boot link), then `--uninstall` and `--uninstall --purge`. It also stages the tarball with the stager built from the latest release tag, so a release the installed version cannot stage fails ([ADR 0032](adr/0032-self-update-forward-compatibility.md)), and runs the signature cases (ADR 0007) with throwaway minisign keys from the host (`minisign` from `mise.toml`): no `.sig` refuses (`--insecure` hint); `--insecure` installs and writes no key; a valid `.sig` installs and stores the tarball key; a tarball with another key refuses ("differs from the installed key") and installs with `--rotate-key`; a `.sig` from another key and a tampered `checksums.txt` both refuse with "signature check failed". The real release key is never used. `mise run test:port80` checks the dual-stack port swap, exact LuCI listener restoration, rollback and retry after interruption, and refusal when another process owns port 80. Both packaging suites run on arm64 and are outside `mise run check`. A booted container counts as up only at procd's `- init complete -`: its S98sysntpd waits ~30s on a `ubus call network.interface dump` that container netifd never answers, so S99travo starts ~35s after boot (a dnsmasq-running check made the post-reboot health wait flaky). CI runs `integration (amd64)` (`mise run test:integration amd64`) on every PR and push to main that touches non-docs files. `integration (arm64)` (native arm runner: `mise run test:integration arm64`, then `test:package`, `test:port80` and `test:update`) runs on release-please PRs and PRs touching packaging or updater code, because it is the slowest leg (see the TODO in `.github/workflows/ci.yml`); run `mise run test:package` locally when a change touches packaging. No arg runs both arches locally. Container fixtures prove format and quoting only, never wireless or netifd behaviour; mark them as such in `testdata/device/<device>-<firmware>/PROVENANCE.md`.

## Hardware layer

Test router: GL-AXT1800, OpenWrt 25.12.6, `ssh root@192.168.1.1` (default; key auth, override via `mise.local.toml`) when the operator has it on LAN. Start from a clean OpenWrt baseline for the release playbook. Before any live test, take a `sysupgrade -b` backup to the operator's machine and keep it outside the repo. Pause competing configuration writers and restore any paused processes afterwards. Diff `/etc/config/*` and the crontab against the backup after rollback tests. Never `wifi` / `wifi up/down/reload`. GET-only first.

`hardware`-tagged tests (`internal/txn/hardware_test.go`, `internal/dnslayer/hardware_test.go`, `internal/captive/hardware_test.go`) run ON the router from Ethernet: cross-compile with `GOOS=linux GOARCH=arm64 go test -tags hardware -c`, copy with `scp -O`, run with `-test.timeout` (no `timeout` in BusyBox). They change live wireless/DNS state and rely on the watchdog/stack to restore it; take a sysupgrade backup first and pause competing configuration writers. The reboot test needs a temporary boot hook that calls `Recover`; remove it after. Results of the first run: `testdata/device/axt1800-25.12.6/SPIKES.md`.


## Web

`pnpm -C web check`: Biome, svelte-check, Vitest (pure logic and server-rendered components), build, UI size report.

**Browser tests and accessibility.** `mise run e2e` builds `web/dist`, starts the mock daemon (both normal and `--mock-firstrun`) from `web/playwright.config.ts`, and runs the Playwright suite in `web/e2e/` locally and in CI (`pnpm -C web exec playwright install chromium` installs Chromium once locally):
- `auth.spec.ts`: first-run setup, login, logout, `returnTo`, deep links with reload, legacy paths, unknown paths and `?connect` (ADR 0042).
- `csp.spec.ts`: daemon-served UI with real CSP headers, inline theme bootstrap and zero CSP violations or uncaught exceptions.
- `charts.spec.ts`: history and daily usage charts (ADR 0038) at 390 px and 1280 px in light and dark, verifying series rendering, hover and keyboard readouts, theme repaints, zero overflow, lazy uPlot chunk loading and zero CSP errors.
- `wifi-profiles.spec.ts`: saved uplinks (#72) save, duplicate refusal, reorder, rollback and connected-profile forget warning at 390 px in light and dark.
- `components.spec.ts`: keyboard/focus traps, form validation, confirmations, transaction controls, mobile drawer and `InfoTip` at 390 px and 1280 px in dark mode (ADR 0013; light/dark contrast is verified on every route in `a11y.spec.ts`).
- `mutations.spec.ts`: single-request TanStack mutations (DDNS, SSH keys, Clients reservations) and SQM sidebar visibility after install without reload.
- `port-forwards.spec.ts`: adding, editing and switching a port forward, a refusal that reopens the dialog with the edits, and the devices table on a phone.
- `network-map.spec.ts`: the dashboard map from 320 px to 1440 px: centring, distances, cut or overlapping text, also with old values, a login page and long names; its details by touch, and Retry.
- `uplinks.spec.ts`, `vpn-profiles.spec.ts`: the uplink list with its dialogs, and WireGuard profiles (add, use, keep, delete).
- `wifi-share.spec.ts`, `wifi-ap-edit.spec.ts`, `wifi-connected-network.spec.ts`: the QR code and password of an access point, a refused access point edit, and the Connected mark in the scan.
- `a11y.spec.ts`: WCAG 2.1 A/AA checks via `@axe-core/playwright` on every route in `ROUTE_LIST` in light and dark mode.

**Screenshots.** A PR that changes what the UI shows carries a few images of the key elements it changes, chosen by the author, each with a caption a reviewer can check against the diff. Not every changed shot, not full pages, no list of what was left out.

1. Triage locally: `mise run screenshots:compare -- origin/main '-1280-light|-390-light'` builds the base in a temporary worktree and this tree, and writes every changed shot as a full-page Before | After with the changed regions boxed to `web/screenshots-diff/` (`index.md` lists them). Look at them; fix what you did not mean to change. This output is for you, never for the PR.
2. Pick the key elements: one entry per thing the reviewer should see, usually one width and theme each. Write a marks file:
   ```json
   {
     "clients": [{ "caption": "Empty states use the registry `empty` block: centred, with an icon tile.", "selectors": ["[data-slot=empty]"] }],
     "vpn": [{ "caption": "Link rows are built from `item`: same content, 6 px taller.", "selectors": ["main [data-slot=settings-row]"] }]
   }
   ```
   The key is the shot name without `-<width>-<theme>.png`. Each selector shows its first match in the page; list several selectors to show several elements. The crop is their union plus 24 px. A caption says what changed and why, in one sentence.
3. `mise run screenshots:compare -- origin/main <MATCH> <MARKS>` now writes only the crops: for each entry, the same region of the base and head shot side by side (`<shot>--<n>.png`), and `index.md` with each image and its caption. It warns about a key that names no shot and an entry whose elements are visible in neither shot (an element below the fold is not in the shot: pick a narrower width or another view). Open every crop before publishing.
4. After the PR is open, `mise run screenshots:publish -- <PR number>` attaches the crops under a "Screenshots" heading at the end of the PR body, each under its caption (GitHub attachments, nothing is pushed); the text above that heading stays. Re-run both after later visual commits: the section is replaced.

`mise run screenshots` writes PNGs for UI PRs to `web/screenshots/` using Playwright (`web/scripts/screenshots.mjs`, `web/scripts/screenshots-overlays.mjs`), including the shared overlays (`system-reboot-dialog`, `wifi-ap-disable-dialog`, `wifi-pending-toast`, `vpn-error-toast`; responses stubbed via `page.route`). `web/scripts/screenshot-diff.mjs` performs the diff and crop canvas work in Playwright.

