# 0018 Multi-WAN failover with mwan3

Status: accepted; amended in place by #277, #350, #356 and #417, see "Failover and Tailscale", "Stale mangle base chains", "Interface metrics", "Configurable uplink priority" and "Routing next to Tailscale" below (recorded before the one-ADR-per-decision rule in [README](README.md)); the mutual exclusion in "Failover and Tailscale" is replaced by [0047](0047-failover-next-to-tailscale.md); how Enable saves the settings is amended by [0049](0049-failover-choice-follows-the-transaction.md)

## Context

Invariants §9 and device-facts §9 fix the rules for failover (Travo's JSON is the source of
truth, `travo_` sections, provenance ownership, no delete of foreign sections, staged apply,
IPv4 only). The mwan3 2.12.0 package of the 25.12.6 feed was inspected without installing it
(`testdata/device/axt1800-25.12.6/mwan3/`):

- Its `/etc/config/mwan3` ships interfaces `wan` (enabled, four `track_ip`), `wan6`, `wanb`,
  `wanb6` (disabled), ten members, five policies and three catch-all rules `https`,
  `default_rule_v4`, `default_rule_v6` into policy `balanced`. With no healthy member this
  policy is `unreachable`: the outage of device-facts §9.
- mwan3 keys `config interface` sections by the netifd interface NAME. A `travo_wan`
  interface section would track nothing.
- mwan3 evaluates rules in config order; the first match wins.
- Its init script reloads on `procd_add_reload_trigger 'mwan3'`.

## Decision

- Generated sections: member `travo_m_<uplink>` (metric = priority, weight 1), policy
  `travo_failover` (`last_resort default`: with every member down the main table is used, not
  `unreachable`), rule `travo_v4` (0.0.0.0/0, ipv4 → travo_failover), rule `travo_v6`
  (::/0, ipv6 → `default`, IPv6 stays on the main table; no IPv6 policy, the deliberate
  ceiling). Both rules are moved to positions 0 and 1 with `uci reorder`, so no stock rule
  matches first. Stock sections are never deleted or edited.
- Interface sections are the one exception to the `travo_` prefix, forced by mwan3: Travo
  creates `wan`/`wwan`/`usbtether` when missing and ADOPTS an existing one (the stock `wan`),
  owning only `enabled`, `family` and the tracking options below. Adopting is a loud warning.
  An interface section is never deleted; an uplink dropped from the list gets `enabled 0`.
- Tracking (#277, supersedes "liveness from netifd, no `track_ip`"): mwan3 only puts a member
  into a policy once mwan3track reports its interface online. Without `track_ip` no tracker
  runs, `mwan3 interfaces` says "unknown and tracking is disabled" and `travo_failover` never
  gets a member, so every packet takes the main table (seen live on the AXT1800). Every Travo
  interface section therefore carries `track_ip 1.1.1.1` and `8.8.8.8` (two independent anycast
  resolvers, by address so tracking needs no DNS during an outage), `reliability 1` (one reply
  per round is enough: one target filtering ICMP does not flap the uplink), `count 1`,
  `interval 5`, `down 3` (offline after 3 failed rounds, ~15 s; 12 s measured live) and `up 6`
  (online after 6 good rounds, 30 s: the failback hold-down of invariants §9). These are
  constants for now; making them configurable is a later settings change. The owned set grew,
  so the fingerprint schema is `travo-mwan3/2`: sections stamped by a pre-release build read as
  operator-edited once and are overwritten (failover never shipped in a release).
- Provenance: every written section carries `travo_fp`, a hash of its name, type and owned
  values under a schema tag (not the build version, so an upgrade does not orphan sections).
  Owned = stamp present and still matching. A stamped section whose owned values were changed
  by hand is overwritten with a loud `operator_edited` warning; a stale one is deleted only
  while its stamp matches, otherwise kept with a `stale_edited` warning.
- Writes are set-if-different, so re-applying unchanged settings stages nothing.
- `luci-app-mwan3` is not needed: Travo stages with the uci CLI under its own locks and the
  transaction watchdog (ADR 0005), not rpcd `uci apply`, so the missing-ACL failure of
  device-facts §9 does not apply.
- Failback hold-down and the priority walk are mwan3's own: members in metric order, the
  lowest metric that is online wins; an interface comes back online on netifd `ifup`.

- Lifecycle (#209): `mwan3` is installed through the `PackageManager` port under guard
  `failover-install-in-progress` and immediately stopped and disabled, so its stock config never
  runs. Enable (needs a real outbound probe online first) stages the plan in ONE `mwan3`
  transaction; the probe restarts mwan3 and proves every managed section reads back stamped, the
  Travo rules on top, mwan3 running and the outbound probe online, then the user confirms.
- The probe also proves mwan3 routes by the policy (#277), since a request through the main
  table succeeds without mwan3 doing anything: `mwan3 interfaces` reports every chosen uplink
  "online and tracking is active", and `iptables -t mangle -S` shows `mwan3_hook` on PREROUTING
  and OUTPUT, the first `mwan3_rules` jump going to `mwan3_policy_travo_failover`, and that
  chain marking for the first uplink (comment `"<uplink> 1 1"`). Enabling therefore needs every
  chosen uplink online. The probe reads through the `MWAN3Reader` device port.
  Disable stops and disables mwan3 under guard `failover-service-in-progress` and keeps the config.
  It then removes what mwan3 left in `ip`/`ip6 mangle` (see "Failover and Tailscale" below).
  A reconciler (every 5 s, lifecycle worker) keeps mwan3 running exactly while the settings say
  enabled and the committed config is active: it stops mwan3 after a rollback restored the stock
  config, and start/boot-enables it after the user confirmed. It does nothing while a transaction
  awaits confirmation or a failover guard is kept.

## Consequences

- mwan3 2.12.0 drives its state machine through `iptables -t mangle -S` (iptables-nft on fw4).
  It works on 25.12.6 (container: tracking, policy switch and router-local failover with
  masquerade), but iptables-nft refuses to list a table holding native nft rules ("table `mangle'
  is incompatible, use 'nft' tool"). mwan3 then misreads its table as empty and its batches fail
  ("Chain already exists"), at the latest on restart; `mwan3 status` fails. Tailscale's nftables
  mode (the OpenWrt package default) writes native connmark rules into `ip`/`ip6 mangle`. With
  such a rule present the probe fails and the apply rolls back.
  Failover and Tailscale are therefore mutually exclusive (below).

- A rollback of the FIRST apply restores the stock config while mwan3 runs; its catch-all rules
  can be live for up to one reconciler tick (5 s) before mwan3 is stopped.

- An operator's own mwan3 rules placed above Travo's by hand are moved below on the next
  apply. Their sections are not otherwise touched.
- The 30 s failback hold-down of invariants §9 relies on mwan3 hotplug timing; the hardware
  playbook measures it before the invariant is marked `[HW]`.

## Failover and Tailscale (0.2.0, #277)

Verified on the AXT1800: Tailscale runs with `fw_mode nftables` (package default) and writes
native connmark rules (mask `0x00ff0000`) into `ip`/`ip6 mangle`. mwan3 2.12.0 reads its state
only through `iptables -t mangle -S`, which then fails, so it can neither create nor delete its
chains (router log: `create_policies_iptables (travo_failover): iptables-restore: line 2 failed:
Chain already exists`), and its chains stay in `ip mangle` after it stops.

Decision (operator, option b): for 0.2.0 failover and Tailscale are mutually exclusive.

- Enabling failover while the `tailscale` package is installed and tailscaled runs or is
  boot-enabled (`/etc/init.d/tailscale enabled`) answers 409 `failover_tailscale_conflict`: a
  stopped tailscaled with autostart on would come back after a reboot and break mwan3. The
  user stops it and disables its autostart, or removes Tailscale. Installing Tailscale or bringing it up (login) while the failover
  settings say enabled answers 409 `tailscale_failover_conflict`. Both checks run under one mutex
  shared by the two services, held through the whole failover apply, so neither can start
  between the other's check and its settings write. A refusal writes nothing and keeps no guard.
  A failed presence or settings read is an error, never "absent".
- Disable removes mwan3's leftovers through the `MangleCleaner` device port: it reads
  `nft -j list ruleset ip|ip6`, takes the `mwan3_*` chains of table `mangle` and the rules in
  PREROUTING/OUTPUT/POSTROUTING that jump into them, and deletes them in one `nft -f -`
  transaction (rules, then flush every chain, then delete every chain). Every other chain and
  rule stays; a foreign rule elsewhere that jumps into a `mwan3_` chain refuses the cleanup.
  It is idempotent (nothing to delete, no nft call) and a re-read must find nothing left.
  Container captures: `testdata/container/openwrt-25.12.6/mwan3/nft-ruleset-*.json`.

Why: mwan3 has no nft backend, and teaching it to coexist means changing Tailscale's firewall
mode, which needs its own hardware validation. Refusing the combination is safe and small;
option (a), switching Tailscale to `fw_mode iptables` while failover is on, is tracked in the
follow-up issue (#279).

Limits: only a Tailscale that is stopped AND boot-disabled lets failover enable. Starting
or boot-enabling tailscaled by hand (LuCI, shell) while failover is on bypasses Travo's check
and breaks mwan3 again; Travo's own install and login refuse it.

## Stale mangle base chains, probe reasons, one-subnet uplinks (0.2.0, #277)

Verified on the AXT1800 (SPIKES.md "Failover apply probe and live failover"): after Tailscale
stopped, `ip`/`ip6 mangle` kept two empty base chains, OUTPUT as `type filter`. iptables-nft
builds mangle OUTPUT as `type route`, so mwan3's `set_general_iptables` batch failed ("CHAIN_ADD
failed (File exists): chain OUTPUT"), `mwan3_hook` never existed and every apply rolled back
although mwan3track reported the uplinks online.

Decisions:
- Before mwan3 starts, Enable reads `nft -j list ruleset ip|ip6` and deletes every base chain of
  table `mangle` that does not match iptables-nft's built-in (PREROUTING/INPUT/FORWARD/
  POSTROUTING `filter`, OUTPUT `route`, priority -150) when it holds no rule and its policy is
  accept: such a chain filters nothing, so deleting it changes no traffic. The delete is
  `delete chain` only, never `flush`, in one `nft -f` transaction: nft refuses to delete a chain
  that gained a rule since the read, and the ruleset is re-read afterwards. One that holds a rule
  or drops refuses with 409 `failover_mangle_incompatible` and nothing is deleted; so does an
  `iptables -t mangle -S` that fails or still reports the table incompatible. This is the one
  exception to "foreign chains are never touched" (invariants §9). It runs outside the
  transaction: a rollback does not bring the chains back, and iptables-nft recreates compatible
  ones as needed.
- The probe names its failed check (`config`, `service`, `tracking`, `hook`, `first_rule`,
  `policy_mark`, `route_rules` (#417), `outbound`): logged at WARN before the rollback and returned as `reason` plus
  `detail` in the rolled-back transaction answer of `POST /api/v1/failover`; the Failover card
  shows it.
- Uplinks whose IPv4 prefixes overlap (cable and WiFi to the same home router) are refused with
  409 `failover_same_subnet`. Live, the backup's tracking failed together with the primary and the
  policy had no member for the whole outage; the probe cannot see this because both are online
  at apply time.

Why: deleting a behaviour-free chain is the smallest change that lets mwan3 run, and the user
cannot fix it in the UI. A chain with rules or a drop policy might be someone's firewall, so it
stays and the user decides.

## Interface metrics (#350)

mwan3 builds each uplink's routing table by copying that interface's default route from `main`.
Linux refuses two default routes with the same metric in `main`: when both `wan` and `wwan`
carry netifd's default metric `0`, whichever came up first keeps the sole default route, the
second gets no entry in its mwan3 table (e.g. table 1), and mwan3 never marks it online.

Decisions:
- Every uplink interface carries its own fixed netifd metric: `wan` keeps stock (`0`),
  `usbtether` keeps `10` (ADR 0019), and WiFi Join writes `network.wwan.metric='20'`
  (set-if-different, for both new and existing `wwan` sections).
- Interface metrics only keep default routes apart in `main` (and order uplinks while failover is
  off); failover priority comes solely from mwan3 member metrics (`travo_m_<uplink>`).
- Failover `Enable` reads each chosen uplink's `metric` from `network.interface.<name> status`
  and refuses a clash before any write with 409 `failover_same_metric`, telling the user to join
  the WiFi uplink again. This covers a `wwan` section created before this change.

Why Join writes it instead of failover `Enable`: Join already owns `network.wwan` inside its
confirmed `wireless` + `network` + `firewall` transaction, so `wwan` gets metric `20` as soon as
it is created or re-joined. Keeping failover `Enable` to `/etc/config/mwan3` avoids mutating
`network` (and bouncing an active uplink) during a failover apply, and avoids an install-time
config migration.

## Configurable uplink priority (#356)

Users with multiple uplinks (Ethernet, WiFi, USB tethering) want to choose which uplink the
router prefers even when mwan3 failover is off, and keep mwan3 aligned when failover is on.

Decisions:
- The 3-uplink priority order is persisted in UCI as the list `travo.main.uplink_priority`,
  defaulting to Ethernet → WiFi → USB (`wan`, `wwan`, `usbtether`) when absent.
- Rank 1, 2, 3 map to fixed OpenWrt interface metrics `10`, `20`, `30` (never exposed as raw
  metric numbers in the UI).
- `PUT /api/v1/uplinks/priority` stages `travo.main.uplink_priority` and `network.<if>.metric`
  (set-if-different, only for uplink interfaces that exist in `/etc/config/network`) in one
  guarded transaction with confirm window and rollback watchdog. When mwan3 failover is enabled
  and the relative order of its active uplinks changes, `mwan3` member metrics and
  `travo_failover.use_member` are updated in the same transaction (and `failover.json` is updated
  once the transaction reaches `pending`). When failover is disabled, `mwan3` is untouched.
- WiFi Join (`network.wwan.metric`) and USB tethering enable (`network.usbtether.metric`) look
  up the configured metric for their uplink from `travo.main.uplink_priority` (defaulting to
  `wan=10`, `wwan=20`, `usbtether=30`). #350's `failover_same_metric` check stays intact to
  protect against pre-existing or operator-edited shared metrics.

## Routing next to Tailscale (#417)

Groundwork for running failover and Tailscale together (#288); until #418 the two still exclude
each other. tailscaled 1.104.1 has its own mwan3 special case: when it starts and finds
`/etc/config/mwan3` plus an `ip rule` with priority 2001 to 2004 and a mark, it installs its rules
at 13xx, otherwise at 52xx (as captured in `testdata/device/axt1800-25.12.6/tailscale/ip-rule-up.txt`).
mwan3's own rules sit between the two at 2001 and up. A model of these rules in network namespaces
(#288; not yet measured on hardware) shows a gap either way, with the first uplink's link up but
its upstream dead:

- 13xx: tailscaled's own packets go to `main`, so they stay on the dead uplink.
- 52xx: LAN traffic to tailnet peers carries mwan3's mark and leaves through the uplink.

Decisions:
- Failover `Enable` also writes `network` rule sections, in the same transaction as `mwan3`:

  | Section | Match | Table | Priority |
  |---|---|---|---|
  | `travo_fo_<uplink>` | tailscaled's mark `0x80000` plus the uplink's mwan3 mark, mask `0xff3f00` | the uplink's mwan3 table | 900 + id |
  | `travo_fo_self` | tailscaled's mark, mask `0xff0000` | `main` | 980 |
  | `travo_fo_tailnet` | destination 100.64.0.0/10 | 52 (tailscaled's) | 990 |

  They stay below 1000 because mwan3's stop deletes every rule from 1000 to 3999.
- `travo_fo_self` keeps tailscaled's packets to other 100.64.0.0/10 addresses (an uplink behind
  carrier NAT) out of table 52; with an exit node set they would loop into the tunnel.
- All of 100.64.0.0/10 is looked up in table 52. It has routes only for actual peers, so any other
  address falls through to mwan3's rules and `main`.
- mwan3's id of an uplink (its table and mark) is the position of its section among all
  `interface` sections. The apply probe checks it against the `mwan3_iface_in_<uplink>` marks and
  checks the rules in the kernel (`ip -4 rule`), not in UCI (check `route_rules`). A `mmx_mask`
  changed by hand, or a name given to one of mwan3's tables in `/etc/iproute2/rt_tables`, fails
  this check and rolls back.
- The rules are owned by name, like Travo's firewall sections; a section of another type on one of
  the names is 409 `failover_conflict`. They carry no `travo_fp`: nothing else has a reason to
  write these names, and an edited rule is replaced on the next apply.
- They are written whether or not Tailscale is installed, and Disable keeps them like the `mwan3`
  config. They change nothing then: without tailscaled no packet carries its mark and table 52 is
  empty; with tailscaled but without mwan3 no packet carries an uplink mark, and the other two
  repeat what tailscaled's own rules (5210, 5270) do.

This amends "Interface metrics", which kept `network` out of a failover apply so that no active
uplink bounces: adding a rule section is not expected to restart an interface (checked in the
hardware playbook), and the uplink priority change already commits both configs together.
