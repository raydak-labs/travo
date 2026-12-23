# 0050 A proven WiFi Join from a wired client confirms itself

Status: accepted (#426); the forwarding table on the AXT1800's Ethernet ports is still to be checked on hardware

Adds the third self-confirm exception to [invariants](../invariants.md) §1, after
[0027](0027-wifi-schedule.md) and [0029](0029-slide-switch-self-confirm.md). Builds on the caller
classes of [0011](0011-lockout-classification.md).

## Context

Every Join waited 60 s for "Keep this change?" and rolled back without an answer. The question
protects a caller whose own path to the router may break. A client on a cable does not use the
radios a Join changes, so for it the prompt only undoes joins that worked.

## Decision

A Join is kept without the user when its probe passed and the caller is proven to be wired.
Everything else waits for the user and rolls back as before.

- **Trigger.** `POST /api/v1/wifi/join` only. Selecting a saved uplink runs the same Join but does
  not ask for this and passes no caller, so it keeps the prompt. AP edits, guest AP, WiFi setup,
  the MAC policy and Disconnect start their own transactions and are not affected.
- **Probe.** The Join probe, unchanged: a fresh STA link with carrier, its own kernel default route
  ([0048](0048-uplink-proof-own-route.md)) and every expected AP up. A failed probe rolls back. The
  confirm runs right after the probe, never on a timer, and through `txn.Manager.Confirm`, which
  races the watchdog for the same claim file as the user's confirm.
- **Wired.** All of these, read by the daemon for the source address of the request:
  1. The caller classifies as `ethernet`: in a LAN bridge subnet and in no uplink subnet, with a
     neighbour entry, and on no AP's station list while every list was readable.
  2. The bridge's forwarding table (`/sys/class/net/<bridge>/brforward`) has the caller's MAC, and
     every port it was learned on is an Ethernet netdev by its sysfs medium.
  3. The kernel answers the caller from the bridge's own address.
- **Lockout.** The proof is taken twice: under the transaction's locks before anything is staged,
  and again after the probe. The second one catches a caller that moved to WiFi and a joined network
  whose subnet or routes cover the caller. A fact that is missing, unreadable or not read within 5 s
  means "not wired". The request body has no field for any of this.

The answer carries `confirmed` instead of `pending`, and the page says the change was kept.

## Options considered

- **The `ethernet` class alone.** Rejected: it means "on no station list". A device behind a WDS
  station or a mesh link is on none either, and the lists are read one after another, so a roaming
  phone can miss all of them. That is good enough to skip a warning, not to skip the rollback.
- **WiFi clients on an AP the Join leaves alone.** Left out by the owner's decision: the Join
  restarts radios, and the client may roam while it runs.
- **Let the page confirm.** Rejected: the browser does not know its link to the router.

## Consequences

- A wired client keeps the prompt when the proof is not available: no AP is enabled (the class needs
  one), the LAN port is a USB adapter, the client uses IPv6 or an SSH tunnel (loopback), or its MAC
  is not in the forwarding table.
- A device behind an access point or switch plugged into a LAN port counts as wired. Its path to the
  router is that cable, which a Join does not touch.
- The second proof misses a laptop behind a switch that moves to WiFi during the Join. The switch
  keeps the router's port up, so the laptop's STALE neighbour entry and its forwarding entry can stay
  for up to about 300 s (the kernel's default ageing time) and still say "wired". Such a Join is kept.
- A proxy on a wired LAN host is judged by that host's link, also when it serves a user on WiFi.
- An API token used from a wired host gets `confirmed` too; a later confirm call answers 404.
- A wired client that wants the old network back joins it again; there is no window to roll back.
