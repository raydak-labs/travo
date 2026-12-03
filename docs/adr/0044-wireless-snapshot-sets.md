# 0044 A wireless transaction's config set covers every config it writes

Status: accepted (#325); replaces the line "Wireless snapshot sets include firewall + dhcp" in [invariants](../invariants.md) §7

Builds on [0005](0005-transactions-and-watchdog.md) (snapshot, per-config locks, foreign staged changes).

## Context

The invariant said every wireless transaction snapshots `firewall` and `dhcp` next to `wireless`. That line dates from the first spec commit and was never true of the sets `internal/wifi` passes to `Txns.Begin`; the later operations (uplink disconnect, MAC change) followed the code, not the line:

| Operation | Set |
| --- | --- |
| Join (`join.go`) | `wireless`, `network`, `firewall` |
| AP edit (`ap.go`) | `wireless`, `network`, `firewall` |
| WiFi setup (`setup.go`) | `wireless`, `network`, `firewall` |
| Uplink disconnect (`disconnect.go`) | `wireless`, `network`, `firewall` |
| Uplink MAC change (`mac.go`) | `wireless` |
| Guest AP (`guest.go`) | `wireless`, `network`, `firewall`, `dhcp` |

A set decides which configs the transaction snapshots, commits and restores on rollback (`internal/txn/txn.go` `Begin`, `applyLive`), plus which write locks it takes and which foreign staged change refuses it (`txn.ErrForeignStaged` is returned per locked config).

## Options considered

1. **Add `dhcp` to every set.** Rejected: no Join, AP edit, setup, disconnect or MAC write touches `dhcp` (the one `dhcp` hit outside `guest.go` is `network.wwan proto=dhcp` in `join_plan.go`, a `network` write). Snapshotting it would protect nothing, and a pending LuCI `dhcp` edit would start refusing every one of those changes with `ErrForeignStaged`.
2. **Narrow the invariant to what the code does.** Chosen.

## Decision

A wireless transaction's config set covers every config it writes. A set may be wider than what a given call stages, but never narrower:

- Join, AP edit, WiFi setup and uplink disconnect: `wireless`, `network`, `firewall`.
- Uplink MAC change: `wireless`.
- Guest AP: those three plus `dhcp`, because it writes `dhcp.guest`.

AP edit, WiFi setup and uplink disconnect keep `wireless` + `network` + `firewall` although they stage `wireless` only (disconnect leaves `network.wwan` and the `wan` zone untouched, [0037](0037-wifi-uplink-disconnect-and-displaced-ap-restore.md)): each call site already passes the same set as Join, and #325 keeps the code instead of narrowing them. The cost of the wider set is mainly that a foreign staged `network` or `firewall` change refuses them, as it already refuses Join; they also hold those write locks and a rollback restores those files. `dhcp` is left out of every set except the guest AP's, because only `guest.go` writes `dhcp`.

A change that starts writing another config adds it to its set in the same PR, so the snapshot, the lock and the rollback cover it.

## Consequences

- A pending foreign `dhcp` change does not block Join, AP edit, setup, disconnect or the MAC change; it still blocks the guest AP.
- Nothing changes in code or behaviour.
