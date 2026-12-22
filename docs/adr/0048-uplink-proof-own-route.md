# 0048 An uplink is proven by its own default route, not the preferred one

Status: accepted (#425)

## Context

The WiFi Join and uplink MAC probes required the kernel's preferred IPv4 default route to leave
through the STA. Uplinks carry distinct metrics ([0018](0018-mwan3-failover.md) "Interface
metrics") and `wan` ranks above `wwan` by default, so with an Ethernet cable plugged in the STA
never wins the election and every Join rolled back.

## Decision

Both probes require a fresh STA kernel link with carrier and a usable default route on that link in
the kernel table. The port is `LinkRouteReader.DefaultIPv4RouteVia`: it drops the default routes
that sit on exactly one other link, except the tunnel's (`wg0`), then ranks what is left as `DefaultIPv4Route` does. A default
route with no single link (blackhole, multipath) or one that cannot be read still fails the proof
when it ranks ahead, and so does a `wg0` default route. Without another uplink's default route in
the table the result is the same as before.

Route proofs that ask which uplink carries traffic keep reading the preferred route: captive DHCP
renew, WAN settings, the tunnel.

## Why

The election answers which uplink carries traffic, which the Join does not change. A probe through
the STA (ping bound to the device) was not chosen: the Join never required Internet, and a captive
portal would roll it back.

## Limits

The proof does not show that packets get through the new uplink, as before. With a full tunnel up,
`wg0` ranks ahead of the STA and the proof still fails, as before; letting that pass is left open.
