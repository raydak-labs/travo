# Install

## Requirements

- OpenWrt 25.12 or newer on an aarch64 router. Tested on GL.iNet Slate AX (GL-AXT1800); Beryl AX (GL-MT3000) is expected to work.
- Start from a fresh OpenWrt installation.
- You need a root shell on the router (SSH or console).

## Direct on an online router

On an OpenWrt router with internet access, as root:

```sh
wget -qO- https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh | sh
```

To configure WiFi, root password, or timezone in one pass (download first so interactive prompts have a terminal):

```sh
wget -qO /tmp/bootstrap.sh https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh
sh /tmp/bootstrap.sh -- --wifi --password --timezone Europe/Berlin
```

`bootstrap.sh` accepts `--version vX.Y.Z` (default: latest release), verifies the release signature and checksums with `usign` before running `install.sh`, forwards all other options to `install.sh`, and cleans up its temporary directory in `/tmp`.

## Signing key

Releases are signed, and the installer checks the signature before it changes anything. On a first install the public key comes from the same download (trust on first use), so the check proves the tarball matches its own key, not who made it. The installer saves that key to `/etc/travo/minisign.pub`; later installs must match it and refuse a tarball signed with another key unless you pass `--rotate-key`. Updates from the UI check against the key built into the installed Travo.

## Offline (copy from your computer)

1. Download `travo-<version>-aarch64.tar.gz` and `checksums.txt.sig` from the [latest release](https://github.com/raydak-labs/travo/releases/latest).
2. Copy both to the router, for example `scp -O travo-*.tar.gz checksums.txt.sig root@192.168.1.1:/tmp/`.
3. On the router, as root:

```sh
cd /tmp && mkdir -p travo && tar -xzf travo-*-aarch64.tar.gz -C travo
cp checksums.txt.sig travo/
sh travo/install.sh --wifi
```

The installer checks the release signature with the router's `usign` before it changes anything, and refuses an unsigned tarball or one that does not match its signature ([signing key](#signing-key)).

## Installer options

| Option | Effect |
|---|---|
| `--port N` | Serve Travo on `http://<router>:N` and leave LuCI on port 80 |
| `--wifi` | Turn on the router's WiFi: asks for a password, the network is called **Travo** on every band (WPA2/WPA3). `--wifi-name NAME` picks another name; `TRAVO_WIFI_PASSWORD` skips the question in scripts |
| `--password` | Set the router's root/admin password (8–128 characters): asks interactively, or set `TRAVO_ROOT_PASSWORD` in scripts |
| `--timezone TZ` | Set the router's IANA time zone (e.g. `Europe/Berlin`, `America/New_York`, `UTC`) and its OpenWrt POSIX TZ string |
| `--lan CIDR` / `--keep-lan` | The router's address. A first install moves OpenWrt's `192.168.1.1/24`, which hotel networks often use too, to `192.168.50.1/24` |
| `--hostname NAME` / `--keep-hostname` | First-install hostname (default `travo`, replaces factory `OpenWrt` only) |
| `--rotate-key` | Accept a new signing key once, when the release notes announce one |
| `--insecure` | Install an unsigned build you made yourself |
| `--uninstall` | Remove Travo and give port 80 back to LuCI; add `--purge` to delete its settings too |

## First use

The router's address is now `192.168.50.1` (with `--lan CIDR`, the address you chose; with `--keep-lan`, the address it had). The steps below use `192.168.50.1`; with either option, put your address in its place. Unplug and replug the cable (or join the **Travo** WiFi), open `http://192.168.50.1/` and choose the admin password. LuCI moves to `http://192.168.50.1:8080/`.

- Installed without `--wifi`? The banner says the WiFi is off; **WiFi → Set up WiFi** turns it on.
- To get online, press **Connect to WiFi** on the dashboard and pick the hotel's network.
- After `--port N`, open `http://<router>:N/` instead; LuCI stays on port 80.
- `https://<router>/` serves the same UI with a certificate the router made itself. Its fingerprint is in `logread -e travo`. HTTP and HTTPS have separate sign-ins: signing in or out on one leaves the other as it was.
- Settings live in `/etc/config/travo`, so a normal OpenWrt backup or sysupgrade keeps them.

## Uninstall

Use the `install.sh` of the release you installed (its version is shown under **System**). LuCI moves back to port 80 with its original settings.

Online, let `bootstrap.sh` fetch and verify that release:

```sh
wget -qO /tmp/bootstrap.sh https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh
sh /tmp/bootstrap.sh --version vX.Y.Z -- --uninstall          # keep settings
sh /tmp/bootstrap.sh --version vX.Y.Z -- --uninstall --purge  # delete settings too
```

Offline, extract that release's tarball as in [Offline](#offline-copy-from-your-computer), then:

```sh
sh /tmp/travo/install.sh --uninstall          # keep settings
sh /tmp/travo/install.sh --uninstall --purge  # delete settings too
```
