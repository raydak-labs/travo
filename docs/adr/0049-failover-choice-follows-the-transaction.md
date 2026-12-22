# 0049 The saved failover choice follows its transaction

Status: accepted (#427, #421); amends [0018](0018-mwan3-failover.md) "Lifecycle"

## Context

`failover.json` is not part of a transaction's snapshot: a rollback restores only
`/etc/config`. Enable saved `enabled: true` while the change still awaited confirmation, so
after a manual roll back, an expired window, a failed probe or a daemon restart the choice stayed
saved. Tailscale then refused changes as if failover were on, and the reconciler could start mwan3
on a restored config of Travo's that nobody had confirmed. Separately, an enable with the order
`Disable` had kept staged nothing and left failover off (#421).

## Decision

- An enable that changes the choice (off to on, or another order) writes a fresh id to
  `mwan3.travo_failover.travo_apply` in its transaction, and `failover.json` records that id with
  the previous choice before the commit.
- "Enabled" with mwan3 not running counts as off for that previous choice. Older versions saved it
  for enables that had rolled back, and a retry must not return to it.
- "Committed" means the `mwan3` file itself (`device.CommittedUCI`). `uci export` includes staged
  changes, and an enable that dies before its commit can leave its id staged.
- Enable refuses a choice it cannot read, rather than replace the only copy with a default.
  Disable rewrites a torn file.
- Tailscale's gate counts failover as on while mwan3 runs, so it stays closed between a rollback
  and the reconciler's stop.
- The reconciler reports a choice it cannot settle and still stops or starts the services.
- A priority change writes the new order into the choice and its previous one, so saving it needs
  no config read after the transaction is pending.
- Disable turns both the choice and its previous one off, and keeps the id until it is settled.
- Reading the settings takes the new choice while the committed `mwan3` config carries the id, and
  the previous one otherwise. No rollback path has to report back.
- The reconciler settles the file to the choice in effect once no transaction is open. A later
  change of the `mwan3` config then does not bring the previous choice back.
- An enable that keeps the choice writes no id. With nothing else to stage it still answers
  `failover_no_change`.

## Why

Every rollback path restores the config, including the detached watchdog that runs without the
daemon. A callback from the transaction module would miss that one.

## Limits

A change of the uplink order (`PUT /api/v1/uplinks/priority`) still saves the new order once its
transaction is pending, so rolling it back keeps the new order in `failover.json`. Proposed
follow-up: stage the same id and previous choice in that transaction.

A router that already saved "enabled" for a rolled-back enable reads that way until the next
Enable or Disable. If its restored config is Travo's own, the reconciler still starts mwan3.
