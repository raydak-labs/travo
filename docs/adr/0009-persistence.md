# 0009 Persistence without a KV store

Status: accepted; stats history amended by [0026](0026-stats-history.md); saving a kept Join added in #441

UCI is the source of truth (incl. `/etc/config/<name>` for Travo settings). Derived or small state: atomic JSON in `/etc/travo/`. Guards in a separate `/etc/travo-guards/`. No bbolt in 0.1: revocation uses the epoch file, stats history stays in RAM (no per-sample flash writes). History becomes a later task with a retention rule: done in [0026](0026-stats-history.md).

Saved uplink profiles (#72): `wifi-profiles.json` in the state directory owns the ordered preference list and its credentials (mode 0600, atomic replacement, one process-local lock for read/modify/write). UCI owns the live STA configuration. Saving, reordering or forgetting a profile never writes UCI; only selecting one does, through the guarded join transaction, and the outcome of a select never rewrites the store. An absent file is an empty list; an unreadable or invalid file fails closed and is never overwritten by a read or mutation.

A kept Join is saved (#441). When a `POST /api/v1/wifi/join` is kept, by the user's confirm or for a wired caller ([0050](0050-wired-join-self-confirm.md)), its credentials go into the same store. There is no opt-out: a network that worked should be there after another one replaced it, and forgetting it is one click.

- A profile with the same SSID and BSSID gets the new key and security in place, with its ID and priority unchanged. Otherwise the network is added at the lowest priority. Unchanged credentials cause no write.
- A Join that was rolled back or expired saves nothing.
- Saving never fails the Join. The transaction answer that reports the Join as kept carries `saved_uplink`: `saved`, `limit` (32 profiles, none matching) or `failed` (store unreadable or not writable), and the page says so.
- Between the Join and its outcome the key is held in the daemon's memory only, for at most the confirm window plus 30 s. If the daemon restarts in that time, the user can still confirm and the connection stays, but the network is not saved; the answer then has no `saved_uplink`. Rejected: writing the key to disk before the outcome is known, and reading it back from UCI on confirm, because a transaction does not say whether it was a Join from the scan list or a select, and the UCI encryption would have to be mapped back.

WireGuard profiles (`internal/vpnprofiles/config.go`): the wg-quick `.conf` parser is kept in-repo rather than using a library. No maintained Go library parses wg-quick files (`wgctrl` talks to the kernel only), and generic INI libraries merge or drop repeated `[Peer]` sections.
