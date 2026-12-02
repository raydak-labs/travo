# 0009 Persistence without a KV store

Status: accepted; stats history amended by [0026](0026-stats-history.md)

UCI is the source of truth (incl. `/etc/config/<name>` for Travo settings). Derived or small state: atomic JSON in `/etc/travo/`. Guards in a separate `/etc/travo-guards/`. No bbolt in 0.1: revocation uses the epoch file, stats history stays in RAM (no per-sample flash writes). History becomes a later task with a retention rule: done in [0026](0026-stats-history.md).

Saved uplink profiles (#72): `wifi-profiles.json` in the state directory owns the ordered preference list and its credentials (mode 0600, atomic replacement, one process-local lock for read/modify/write). UCI owns the live STA configuration. Saving, reordering or forgetting a profile never writes UCI; only selecting one does, through the guarded join transaction, and the outcome never rewrites the store. An absent file is an empty list; an unreadable or invalid file fails closed and is never overwritten by a read or mutation.

WireGuard profiles (`internal/vpnprofiles/config.go`): the wg-quick `.conf` parser is kept in-repo rather than using a library. No maintained Go library parses wg-quick files (`wgctrl` talks to the kernel only), and generic INI libraries merge or drop repeated `[Peer]` sections.
