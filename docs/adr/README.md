# Architecture decision records

ADRs record decisions and stay as written. A later decision that changes one is a new ADR, and the old one's status line links it.

| ADR | Decision |
|---|---|
| [0001](0001-clean-room-greenfield.md) | Clean-room rewrite beside old Travo: reuse lessons, not code |
| [0002](0002-single-go-daemon-with-ports.md) | One Go daemon; all OpenWrt access behind `Device` / `PackageManager` ports |
| [0003](0003-api-and-client-generation.md) | Huma generates OpenAPI 3.1, hey-api generates the TypeScript client (validation narrowed by 0031, generator replaced by 0046) |
| [0004](0004-frontend-stack.md) | Svelte 5 SPA with hash routing, Paraglide `en` only (UI size limits removed by 0036) |
| [0005](0005-transactions-and-watchdog.md) | Own transaction layer with an out-of-process rollback watchdog |
| [0006](0006-adguard-package-and-topology.md) | AdGuard Home package on 127.0.0.1:5353 behind dnsmasq, fail-open, memory caps |
| [0007](0007-distribution-and-self-update.md) | Release tarball, install script, signed self-update |
| [0008](0008-auth-and-trust-boundary.md) | Sessions, API tokens and the trust boundary |
| [0009](0009-persistence.md) | UCI as source of truth, atomic JSON state, no KV store |
| [0010](0010-dns-layer-stack.md) | One ordered DNS layer stack |
| [0011](0011-lockout-classification.md) | Classify the caller's path to prevent lockout |
| [0012](0012-os-support-and-package-managers.md) | OpenWrt 25.12 with apk supported, opkg best effort |
| [0013](0013-shadcn-components.md) | Copy only the shadcn-svelte components in use |
| [0014](0014-capped-uplink-reconnect.md) | Uplink reconnect capped at 5 `ifup wwan`, never `wifi up` |
| [0015](0015-no-native-apk-yet.md) | No native `.apk` yet |
| [0016](0016-self-signed-https.md) | Self-signed HTTPS beside plain HTTP |
| [0017](0017-tailscale.md) | Tailscale through the OpenWrt package |
| [0018](0018-mwan3-failover.md) | Multi-WAN failover with mwan3 and `track_ip` |
| [0019](0019-usb-tether-uplink.md) | USB tethering as an uplink |
| [0020](0020-offline-adguard-bundle.md) | AdGuard Home apk shipped as a release asset for offline install (superseded by 0043) |
| [0021](0021-adguard-expert-topology.md) | Opt-in expert topology: AdGuard Home on :53, dnsmasq on :5354 |
| [0022](0022-captive-probe-semantics.md) | Captive portal probe semantics |
| [0023](0023-captive-auto-accept.md) | Automatic click-through for captive portals |
| [0024](0024-daemon-hooks-for-cron-and-buttons.md) | Cron jobs and button scripts call the daemon over a hook socket |
| 0025 | Not used |
| [0026](0026-stats-history.md) | Persistent stats history |
| [0027](0027-wifi-schedule.md) | Scheduled access point on/off via cron |
| [0028](0028-lan-address-change.md) | LAN address change confirmed from the new address |
| [0029](0029-slide-switch-self-confirm.md) | Slide switch actions confirm themselves |
| [0030](0030-firmware-guard-completion.md) | A finished firmware upgrade releases its guard |
| [0031](0031-runtime-validation-only-where-needed.md) | Zod Mini or Valibot only when a UI boundary outside the generated client needs runtime validation |
| [0032](0032-self-update-forward-compatibility.md) | Self-update accepts signed additions; CI stages each release with the previous one |
| [0033](0033-vpn-resolvers-recorded-on-wg0.md) | The tunnel transaction records the applied resolvers on wg0 |
| [0034](0034-first-install-lan-and-wifi.md) | First install: LAN off 192.168.1.0/24, WiFi set up once |
| [0035](0035-join-displace-duplicate-ap.md) | Join displaces a duplicate AP when no radio is free (marked and restored by 0037) |
| [0036](0036-no-ui-size-limits.md) | Drop frontend size limits; keep the build size report and Go binary budget |
| [0037](0037-wifi-uplink-disconnect-and-displaced-ap-restore.md) | Join marks the APs it displaces in UCI; Disconnect and a later Join restore them |
| [0038](0038-uplot-history-charts.md) | uPlot for the history and daily usage charts, loaded as its own lazy chunk |
| [0039](0039-session-cookie-name-by-scheme.md) | The session cookie is named by scheme: `__Host-tg_session` over HTTPS, `tg_session` over HTTP |
| [0040](0040-keep-hash-router.md) | Keep the hash router instead of SvelteKit, for now (superseded by 0042) |
| [0041](0041-tanstack-query.md) | TanStack Query for server state |
| [0042](0042-sveltekit-hash-router.md) | SvelteKit hash router; nested UI tree in the daemon and self-update; one-time install.sh update from 0.15.x |
| [0043](0043-adguard-feed-only.md) | AdGuard Home installs only from the OpenWrt feed, while the Internet probe is online |
| [0044](0044-wireless-snapshot-sets.md) | A wireless transaction's config set covers every config it writes (`dhcp` only for the guest AP) |
| [0045](0045-same-radio-ap-sta-silent-ap.md) | AP + STA on one radio stays rejected: the AP goes off air silently (no ath11k crash) |
| [0046](0046-orval-client.md) | Orval generates the TypeScript client; own transport with hooks (replaces hey-api from 0003, 0041) |
| [0047](0047-failover-next-to-tailscale.md) | Failover runs next to Tailscale: Travo switches tailscaled to iptables mode while failover is on; no exit node |
| [0048](0048-uplink-proof-own-route.md) | WiFi Join and uplink MAC prove the STA's own kernel default route, not the preferred one |
| [0049](0049-failover-choice-follows-the-transaction.md) | The saved failover choice counts only while its transaction's config is committed |
| [0050](0050-wired-join-self-confirm.md) | A proven WiFi Join from a wired client confirms itself |
| [0051](0051-page-columns.md) | Pages use two independent columns, tables and charts the full width; motion explains a change |
| [0052](0052-one-uplinks-list.md) | One Uplinks list with order, state and action on the row; data usage has its own page; no page for a single switch |
| [0053](0053-share-wifi-key.md) | A logged-in session can read an access point's key to share it; API tokens cannot |
| [0054](0054-clients-that-left.md) | A client that left the WiFi is offline, on the bridge's evidence |
| [0055](0055-deleted-profile-keys.md) | Deleting a WireGuard profile removes its keys from `wg0`, without a confirm while the tunnel is off |
