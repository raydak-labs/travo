# 0055 Deleting a WireGuard profile removes its keys from wg0

Status: accepted (#455); adds the fourth self-confirm exception to [invariants](../invariants.md) §1

## Context

Enable copies the profile into `network.wg0` and its peers. Deleting the profile only rewrote
Travo's own store, so the private key stayed in `/etc/config/network` although the dialog said it was
removed.

## Decision

- **Tunnel off.** Before the profile is deleted, a WireGuard transaction removes `wg0` and its peers
  when they hold this profile: `travo_profile` names it, or, without a record, the private key is its
  own. When that is refused or fails the profile stays, so nothing claims a removal that did not happen.
- **Tunnel on.** Deleting must not cut the connection, so only the saved profile goes. Turning the
  tunnel off then removes `wg0` instead of disabling it; a rollback brings it back with the tunnel.
- **Self-confirm.** Trigger: the delete request, with the tunnel off. Probe: the uplink still has its
  kernel default route, three readings in a row, when it had one before. Lockout: an interface that is off carries no
  traffic, and LAN, radios and firewall are not touched. Asking "Keep this change?" would put the
  key back when nobody answers.
- Split routes and the VPN zone stay: they hold no secret and apply to the next profile.

## Options considered

- **Refuse to delete the running profile.** Rejected: the page already names a deleted running
  profile, and the refusal would only add a step.
- **Empty the key and keep `wg0`.** Rejected: peers carry preshared keys, and a `wg0` without a key
  is a broken interface for LuCI and netifd.

## Limits

A running tunnel that was applied before `travo_profile` existed is only disabled when its profile is
gone: without the record it could be the user's own configuration.

A tunnel switched off outside Travo (LuCI, `uci`) after its profile was deleted keeps its keys until
Travo turns it on and off again. The keys are looked for once more after the delete, for a tunnel
switched off in between. When that change still waits for its answer they cannot be removed: the log
says so, and they stay until the tunnel is turned on and off again.
