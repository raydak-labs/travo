# 0047 Failover runs next to Tailscale in iptables mode

Status: accepted (#418); replaces the mutual exclusion in [0018](0018-mwan3-failover.md) "Failover
and Tailscale" and the refusals while failover is on in [0017](0017-tailscale.md)

## Context

mwan3 cannot manage its chains next to the native rules tailscaled writes in nftables mode, the
package default (0018). In 0.2.0 the two therefore excluded each other (#277). With `fw_mode
iptables` and `kmod-ipt-nat` they work side by side (SPIKES.md, #288), and the route rules of #417
(0018 "Routing next to Tailscale") send both kinds of traffic the right way.

## Decision

Operator, #288: Travo switches Tailscale's firewall mode together with failover. An exit
node stays refused, since it and failover both decide the default route.

- Enable, when the `tailscale` package is installed, also installs `kmod-ipt-nat`, stops a running
  tailscaled, commits `tailscale.settings.fw_mode=iptables` in the same transaction as `mwan3` and
  `network`, and starts tailscaled after mwan3 if it ran before or starts at boot. It stops first
  because tailscaled's native rules would make the mangle base chain check (0018) refuse. The probe
  also needs the backend state from before and no exit node (check `tailscale`). Tailscale is
  unreachable for these seconds. A change of the uplink order while failover is on leaves tailscaled
  running: it already runs in iptables mode.
- The marker `tailscale.settings.travo_fw_mode=1` says Travo set the mode. A mode that already was
  `iptables` gets no marker and stays after Disable. `kmod-ipt-nat` stays installed.
- Tailscale's init script has no reload trigger, so every change of the mode needs a restart:
  - Enable that ends without a pending transaction restarts tailscaled itself. It stops mwan3 first
    unless failover was on before: if tailscaled then fails to start, the kept guard blocks the
    reconciler, and mwan3 must not stay on its restored stock config.
  - After an expired window the reconciler does it in the tick that stops mwan3. If the restored
    `mwan3` config is an earlier one of Travo's, "tailscaled runs without `fw_mode iptables`" is
    what tells it that failover must not run.
  - Disable sets `nftables`, deletes the marker (direct apply, no confirm: it cannot cut the user
    off) and restarts a running tailscaled, after mwan3's chains are gone.
- `failover-service-in-progress` covers the time tailscaled is stopped until mwan3 starts; from then
  on the transaction guard does. A daemon crash in the probe must not leave a failover guard: it
  would keep the reconciler from stopping an mwan3 that runs on the restored stock config. Disable
  holds the guard from its first step to its last. A kept guard means tailscaled may be stopped, and
  records whether it ran, since it may run without starting at boot. A refused Enable leaves the
  guard, and the retry that starts tailscaled again removes it.
- Exception to "a kept guard stops the reconciler": if mwan3 runs on a config that is not Travo's,
  the reconciler stops it, once per kept failover guard, and leaves the guard. The stock rules can
  cut off the router, and Enable needs internet, so nothing else would end that state by itself.
- Refused before any write: enabling while a Tailscale install or change is unfinished (409
  `failover_tailscale_conflict`), with an exit node selected (409 `failover_exit_node_conflict`), or
  with less than 20 MiB free flash when a package is missing (409 `failover_no_space`).
- While failover is on: installing Tailscale stays refused (409 `tailscale_failover_conflict`),
  because its post-install starts tailscaled in nftables mode before Travo can set the mode. Login
  and switching on need `fw_mode iptables` and the module (409 `tailscale_failover_not_ready`
  otherwise, e.g. failover enabled by an older Travo). Selecting an exit node, or login and
  switching on with one stored, is 409 `tailscale_exit_node_failover`. A stored one shows only once
  tailscaled runs, so switching on starts it, checks, and only then writes the boot link; otherwise
  it is stopped again.
- Both services share one mutex, held through the whole failover apply, so neither changes between
  the other's check and its settings write. A failed presence or settings read is an error, never
  "absent".

## Why

Switching Tailscale instead of mwan3: mwan3 has no nft backend, and `mwan3-nft` is not in the
25.12.6 feed.

## Limits

A mode changed by hand (LuCI, shell) while failover is on is not switched back; if tailscaled runs
meanwhile, the reconciler stops mwan3 (with a warning in the log) until failover is applied again.
Disabling through the API while a new uplink order still awaits confirmation lets the expiring
window bring the marked `iptables` mode back; the next Enable or Disable settles it. If the daemon
crashes after the guard's hand-over and mwan3 is not running afterwards, tailscaled stays stopped
until the user switches it on or the router reboots.

After a switch the tailnet can stay on a DERP relay until failback (#429): on the test router no
direct path formed over a phone hotspot, with or without a switch; over `wan` one formed in some
runs and not in others. The hotspot's NAT is the likely cause, a stale conntrack entry is another
lead; neither is proven. A peer that answers again within 60 s is enough; Travo does not flush
conntrack or restart tailscaled to force a direct path.
