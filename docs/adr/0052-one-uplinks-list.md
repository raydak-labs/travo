# 0052 One Uplinks list; data usage has its own page

Status: accepted. Extends [0051](0051-page-columns.md).

## Context

Internet had seven sections. The same three uplinks appeared in several of them: the current WiFi
uplink, its MAC address, the priority list, Ethernet and USB tethering. The state of an uplink, its
position and the button to stop it were in different places, and USB tethering stood near the bottom.
Splitting the sections over tabs or more menu entries would have kept that and hidden it.

## Decision

- **One row per uplink**, in the preferred order, with its state and the one everyday action:
  Disconnect or Connect (WiFi), Add as uplink or Stop using (USB). Ethernet has no off switch.
- **The row's settings button** opens what is set once: WAN settings, MAC address, phones
  and drivers. A MAC address that is not the factory one shows on the row.
- **Order by arrows on the row, not by dragging.** The order is the uplink priority and was not found
  while it sat in a menu. Arrows work with a keyboard and on a phone and need no library for three
  rows. The order stays a draft until Apply.
- **Failover stays visible** below the list, with a labelled checkbox per uplink: which ones it skips
  must not be hidden.
- **Each setting keeps its own transaction.** MAC, WAN, USB, order and failover are never one Save.
- **State comes from the network map's model** (`topology.ts`), so page and dashboard agree. Unknown
  stays Unknown. Up means an address, not a tested connection.
- **"No internet" needs a test.** While failover runs, mwan3's pings through each uplink decide
  (`states[].online` in the failover status). Without failover only the active uplink is tested, by the
  daemon's connectivity check, which also tells "Login needed" (captive portal). An uplink nobody
  tests keeps its plain state; no extra probes are sent.
- **Not in failover.** While failover runs, an uplink it does not use says "Not in failover" instead of Standby.
- **WiFi links made outside Travo** are listed without an action.
- **Data usage is a page under Internet.** Internet keeps one line: the problem if there is one, else
  the budget or the total.
- **The same on other pages: one thing, one place.** Clients marks a reserved device in the device
  list and removes the reservation in its menu; a second list only appears for reserved devices that
  are not in the first. IPv6 stands with the LAN settings, dynamic DNS with the port forwards
  (Remote access); their own page is gone and `#/network/ipv6` opens LAN.

## Consequences

- Internet is a navigation group with an overview, like VPN and Services.
- Components that own a transaction must stay mounted while their dialog is closed.
