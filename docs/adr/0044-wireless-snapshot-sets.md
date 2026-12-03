# 0044 A wireless transaction snapshots the configs it writes

Status: accepted (#325); narrows the line "Wireless snapshot sets include firewall + dhcp" in [invariants](../invariants.md) §7, which never matched the code

Builds on [0005](0005-transactions-and-watchdog.md) (snapshot, per-config locks, foreign staged changes).

## Context

The invariant said every wireless transaction snapshots `firewall` and `dhcp` next to `wireless`. The sets passed to `Txns.Begin` in `internal/wifi` never matched that, since the first commit:

| Operation | Set |
| --- | --- |
| Join (`join.go`) | `wireless`, `network`, `firewall` |
| AP edit (`ap.go`) | `wireless`, `network`, `firewall` |
| WiFi setup (`setup.go`) | `wireless`, `network`, `firewall` |
| Uplink disconnect (`disconnect.go`) | `wireless`, `network`, `firewall` |
| Uplink MAC change (`mac.go`) | `wireless` |
| Guest AP (`guest.go`) | `wireless`, `network`, `firewall`, `dhcp` |

A set decides three things: what the watchdog restores, which config write locks the transaction takes, and which foreign staged change refuses it (`txn.ErrForeignStaged` is returned per locked config).

## Options considered

1. **Add `dhcp` to every set.** Rejected: no Join, AP edit, setup, disconnect or MAC write touches `dhcp` (the one `dhcp` hit outside `guest.go` is `network.wwan proto=dhcp` in `join_plan.go`, a `network` write). Snapshotting it would protect nothing, and a pending LuCI `dhcp` edit would start refusing every one of those changes with `ErrForeignStaged`.
2. **Narrow the invariant to what the code does.** Chosen.

## Decision

A wireless transaction's config set covers exactly the configs it writes, no more:

- Join, AP edit, WiFi setup and uplink disconnect: `wireless`, `network`, `firewall`.
- Uplink MAC change: `wireless`.
- Guest AP: those three plus `dhcp`, because it writes `dhcp.guest`.

A change that starts writing another config adds it to its set in the same PR, so the snapshot, the lock and the rollback cover it.

## Consequences

- A pending foreign `dhcp` change does not block Join, AP edit, setup, disconnect or the MAC change; it still blocks the guest AP.
- Nothing changes in code or behaviour.
