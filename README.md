<div align="center">

# Travo

**A simple web UI for OpenWrt travel routers: hotel WiFi, captive portals, VPN and ad blocking.**<br>
Runs on the router next to LuCI and never takes LuCI away. Changes that could cut you off roll back by themselves.

[![CI](https://github.com/raydak-labs/travo/actions/workflows/ci.yml/badge.svg)](https://github.com/raydak-labs/travo/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/raydak-labs/travo)](https://github.com/raydak-labs/travo/releases/latest)
[![License](https://img.shields.io/github/license/raydak-labs/travo)](LICENSE)

<img src="docs/images/dashboard-1280-light.png" alt="Travo dashboard on an OpenWrt travel router: network map with uplinks on the left, the router in the middle, clients on the right" width="900">

</div>

## Why

OpenWrt's LuCI can do everything, but it is built for network admins. Joining a hotel network and getting past its login page takes several pages, and one wrong setting can lock you out of the router.

- **Online in a minute**: scan, join, and open the hotel's login page in one click.
- **No lockouts**: WiFi, VPN, firewall and WAN changes wait for your confirmation and roll back if you lose the connection.
- **Private on any network**: WireGuard or Tailscale with a kill switch, and ad blocking for every device you carry.
- **Still OpenWrt**: LuCI keeps working, and settings live in `/etc/config`, so backups and sysupgrade keep them.

Made for travellers who are not network admins, and for power users who want a clean API.

## Install

On an OpenWrt 25.12+ aarch64 router with internet access, as root:

```sh
wget -qO- https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh | sh
```

Then reconnect, open `http://192.168.50.1/` and choose the admin password. LuCI moves to port 8080. Offline install, installer options, first steps and uninstall: [docs/install.md](docs/install.md).

## Features

### Get online

- **WiFi uplinks**: scan and join, saved networks by priority (a join you keep is saved), automatic reconnect, and disconnect that brings back the access points the join turned off, where their radio is free.
- **One uplinks list**: Ethernet, WiFi and a phone over USB in the order you prefer, with failover between them.
- **Captive portals**: Travo spots a hotel or airport login page, offers it in one click and can accept simple ones by itself.

### Privacy

- **VPN**: WireGuard profiles (paste or upload), Tailscale with exit nodes, a kill switch and split tunnelling.
- **Ad and tracker blocking**: AdGuard Home, including DNS over HTTPS.

### Your network

- **Own WiFi**: access point, guest network and an on/off schedule; a QR code or the password lets others join.
- **Clients**: see who is connected and how much each WiFi device uses, give a device a fixed address, block or wake it.
- **History and data usage**: down and up traffic per uplink, clients and uptime over 24 hours or 7 days, and daily data usage.

### Safe and current

- **Safe changes**: anything that could cut you off (WiFi, VPN, firewall, LAN address, WAN) is applied, checked and then waits for you to confirm. Joining a WiFi network from a computer on a cable needs no confirmation once the connection is proven.
- **Updates**: under **System → Firmware**, Travo checks GitHub for signed releases (at most once a day or on demand), verifies the signature, and applies updates with automatic rollback. It also shows newer OpenWrt releases, validates uploaded firmware images, and enables Attended Sysupgrade's login check when installed.
- **API**: create `read` or `admin` Bearer tokens (`tgt_...`) under **System → Access** for LAN scripts (`curl -H "Authorization: Bearer tgt_..." http://192.168.50.1/api/v1/system/info`). Tokens cannot manage tokens, change the password, or flash firmware; the OpenAPI spec is served at `/api/openapi.json`.
- **Works on a phone**, light and dark.

| Internet | VPN | On a phone |
|---|---|---|
| ![Internet page](docs/images/internet-1280-light.png) | ![VPN page](docs/images/vpn-1280-light.png) | ![Dashboard on a phone, dark mode](docs/images/dashboard-390-dark.png) |

## FAQ

### Which routers does Travo support?

OpenWrt 25.12 or newer on aarch64. Tested on GL.iNet Slate AX (GL-AXT1800); Beryl AX (GL-MT3000) is expected to work. Start from a fresh OpenWrt installation ([requirements](docs/install.md#requirements)).

### Does Travo replace LuCI?

No. LuCI moves to port 8080 and keeps working; with `--port N` Travo takes another port and LuCI stays on 80. Uninstalling gives port 80 back to LuCI.

### Does the WireGuard VPN work with IPv6?

No, the tunnel carries IPv4 only. OpenWrt ships with IPv6 on, so turn it off under **Network → LAN** before you switch WireGuard on.

### Why does the dashboard warn about low memory?

On the GL-AXT1800 with OpenWrt 25.12.6, the kernel's available memory slowly drops over hours. Travo warns below 15 MiB; a reboot frees it ([device facts](docs/device-facts.md)).

## Development

Requires [mise](https://mise.jdx.dev). No router needed: the daemon runs against a mock device built from captured router data.

```sh
git clone https://github.com/raydak-labs/travo && cd travo
mise install
mise run dev          # UI on :18092 against the mock daemon on :18081
mise run check        # all checks; must pass before every commit
```

`mise run gen` regenerates the OpenAPI spec and TypeScript client after API changes, `mise run screenshots` renders every page into `web/screenshots/`, and `mise run package` builds the release tarball.

Contributors and coding agents start with [AGENTS.md](AGENTS.md). Work is tracked in [GitHub issues](https://github.com/raydak-labs/travo/issues).

- [Invariants](docs/invariants.md): rules for live state, auth, DNS and WiFi
- [Device facts](docs/device-facts.md): hardware behaviour learned on real routers
- [Testing](docs/testing.md): test layers and E2E/screenshot guides ([hardware playbook](docs/hardware-playbook.md))
- [Web UI](docs/web-ui.md): page rules, dialogs and toasts
- [ADRs](docs/adr/README.md) and [glossary](GLOSSARY.md)

---

<p align="center">
<a href="https://github.com/raydak-labs/travo/issues/new/choose">Report a bug</a> · <a href="SECURITY.md">Security</a> · License: <a href="LICENSE">MIT</a><br>
<sub>Travo is not affiliated with OpenWrt, GL.iNet, AdGuard, Tailscale or WireGuard.</sub>
</p>
