# 0054 A client that left the WiFi is offline, on the bridge's evidence

Status: accepted (#455)

## Context

Every device in the LAN-side neighbour table on no station list was listed as wired. The kernel
keeps an entry for a phone that left for as long as it has room, so every phone that was ever here
stayed "wired" in the list and on the dashboard.

## Decision

Such a neighbour is `offline` when one of these holds, else `lan`:

1. The bridge's forwarding table learned its MAC on access points only.
2. The table has no entry for it, and the daemon last saw it on an access point (memory only).
3. The table has no entry for it, and no bridge port except the access points has a link.

The device that asks is never offline. Nothing is judged while a station list or netifd's device
list cannot be read.

## Options considered

- **Treat `STALE` as gone.** Rejected: an idle wired device is `STALE` too.
- **Require a forwarding entry on an Ethernet port.** Rejected: entries age out after minutes, so an
  idle wired device would go offline.
- **Ping every neighbour.** Rejected: a read must not send traffic, and phones ignore pings asleep.
- **Narrow the neighbour parser.** Rejected: caller and lockout detection need every entry.

## Limits

That a device was on WiFi is only remembered while a page lists the clients. A phone that joined and
left while nobody looked, or before a daemon restart, and longer ago than the forwarding table
remembers, is still listed as wired while a cable is plugged in. The dashboard stream does not know
who asks, so its clients never carry `caller`. The client history chart still counts neighbour entries.
