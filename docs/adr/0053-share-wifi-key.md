# 0053 A session can read an access point's key to share it

Status: accepted. Extends [0008](0008-auth-and-trust-boundary.md).

## Context

Letting someone join the router's WiFi is an everyday task for a traveller. Until now the API never
returned a key, so a forgotten password could only be replaced, which disconnects every device.

## Decision

- `GET /api/v1/wifi/aps/{section}/share` returns name, key and whether the name is hidden, for one
  access point (the guest network included). It is its own route: the access point list stays free of
  keys, so no cache, poll or read token carries one.
- **Session-only.** Whoever is logged in as root can already read the key in LuCI, over SSH or in a
  backup. An API token does not need it.
- **Never an uplink's key.** Passwords of other people's networks are not shown.
- Enterprise, OWE and WEP networks have no one password to pass on: 409 `wifi_no_shared_key`.
- The browser draws the QR code (`uqr`: MIT, no dependencies, 0.1.3); the key goes to no other service
  and never into the query cache.

## Consequences

- On plain HTTP the key crosses the LAN unencrypted, like the login password. The LAN's own WiFi
  encryption or a cable protects it; HTTPS is available ([0016](0016-self-signed-https.md)).
- An open admin tab shows the key in two clicks.
