# 0037 WiFi uplink disconnect and displaced AP restore

Status: accepted (#299); follows [0035](0035-join-displace-duplicate-ap.md)

Extends the WiFi layout rules in [invariants](../invariants.md) §10 and the lockout rules in §2.

## Context

[ADR 0035](0035-join-displace-duplicate-ap.md) lets a Join disable (`wireless.<ap>.disabled='1'`) an AP whose twin (same SSID, same role) stays enabled on another radio, so the uplink STA can take the radio. That AP never came back through Travo: no route disabled the uplink STA, re-enabling the AP returned 409 `wifi_radio_in_use` while the STA held its radio, and a later Join onto the other radio left it off. A user back on Ethernet WAN who wanted dual-band WiFi again had to use LuCI.

Restoring it needs to know which disabled APs Travo turned off, as opposed to APs the operator turned off.

## Options considered

1. **Daemon-side record** (JSON in `/etc/travo/`). Rejected: shadow state beside UCI ([0009](0009-persistence.md), invariants §5); the transaction snapshot does not roll it back with `disabled` ([0005](0005-transactions-and-watchdog.md)), so a rolled-back Join would leave a record of an AP it never disabled.
2. **Infer it** (a disabled AP whose twin is up on another radio). Rejected: indistinguishable from an AP the operator turned off on purpose.
3. **UCI option on the AP section.** Chosen.

## Decision

- **Marker.** A Join that displaces an AP stages `wireless.<ap>.travo_displaced='1'` next to `disabled='1'`, in the existing staging order (no staged state has an enabled AP and STA on one radio). It lives in `/etc/config/wireless`, so rollback removes it with `disabled`, and `sysupgrade` and config backups keep it together with the AP state it describes. Like `network.wg0.travo_dns` ([0033](0033-vpn-resolvers-recorded-on-wg0.md)), netifd is expected to ignore it; the hardware check is part of the Disconnect playbook step.
- **Displaced AP.** A `wifi-iface` with `mode=ap`, `travo_displaced='1'` and `disabled='1'`. Only a displaced AP is ever restored automatically.
- **Explicit AP edits clear it.** An explicit enable (AP edit, WiFi setup, guest AP) or an explicit disable of an enabled AP (AP edit, guest AP) deletes `travo_displaced`, whatever its value: the AP state is now the operator's choice, and no later Disconnect or Join overrides it. Editing the SSID or key of an AP that stays off keeps the mark. WiFi setup leaves an AP on a radio with an enabled STA untouched, mark included. The WiFi schedule turns APs on and off through the AP edit, so it follows the same rules.
- **Restore eligibility.** A displaced AP may come back when its radio is enabled in UCI and live and carries no enabled foreign STA (`mode=sta` not bound to `wwan`, which Travo never disables). The managed `wwan` STA is left to the restoring transaction, which disables or moves it first. A restore stages `disabled='0'` and deletes `travo_displaced`.
- **Disconnect.** `POST /api/v1/wifi/uplink/disconnect` disables every enabled `wwan` STA and restores every eligible displaced AP in one guarded transaction, STAs disabled first. Like the Join restore, it skips a displaced AP whose radio already carries an enabled AP of its role (main or guest), so a radio never ends with two; that AP stays off and keeps its mark for a later Join or Disconnect. It leaves `network.wwan`, the `wan` firewall zone and saved uplinks untouched. The probe proves the STA gone from `network.wireless status` and every expected AP up individually; it needs no default route.
- **Targeted lockout check on Disconnect.** Disconnecting the only uplink does not strand a caller on `br-lan` ([0008](0008-auth-and-trust-boundary.md), invariants §3), so it is not refused for that. It returns 409 `wifi_lockout_risk`, overridable with `acknowledge_lockout: true`, only when the caller classifies as `wifi-client`, or when an enabled AP shares a STA radio and the lockout check over the STA restart layout refuses ([0011](0011-lockout-classification.md)).
- **Join restore.** A Join that moves the STA from radio `R_old` to another radio restores, in the same transaction, the eligible displaced APs on `R_old`, unless an AP of the same role is already enabled on `R_old` or moved onto it. On a dual-radio band swap the twins swap (the displaced twin on `R_old` comes back, the AP on the new radio is displaced) instead of an AP cross-moving onto `R_old`. A displaced twin lets the Join displace an AP only when the same Join restores it. When planning a displace, an AP that has a twin is displaced rather than moved onto `R_old` when the move would keep a displaced AP there off; an AP without a twin moves there only when no other radio takes it. The Join also deletes a stale `travo_displaced` on an enabled AP on `R_old`. Staging order, also for a Join that only moves the STA to another radio: disable STAs, disable and mark newly displaced APs, move APs, restore, stage the STA, enable it last. A re-join on the same radio leaves its displaced APs off. Restored APs count as enabled for the lockout check and the probe proves each one up.
- **Web.** The Disconnect action lives on the Internet page: Internet owns how the router gets online, WiFi owns the networks it offers ([web-ui](../web-ui.md) "Navigation"). `GET /api/v1/wifi` lists every STA netifd reports and marks with `uplink` the ones Disconnect disables, read from the same UCI sections (enabled, bound to `wwan`); a foreign STA is listed with its status but never offered for Disconnect.

## Consequences

- A Join onto the other band brings back the displaced AP on the band the STA leaves and displaces its twin on the band it takes. A Disconnect brings back every eligible displaced AP, so after it the router offers dual-band WiFi again without LuCI.
- An AP enabled in LuCI keeps a stale mark; it is harmless while the AP is on (a restore needs `disabled='1'`), and the next explicit Travo edit of that AP, or the next Disconnect, deletes it. An AP disabled in LuCI after that still carries the mark and reads as displaced. Accepted: LuCI edits bypass Travo's rules.
- A backup taken while an AP is displaced restores the mark with the STA that displaced it, so the pair stays consistent.
